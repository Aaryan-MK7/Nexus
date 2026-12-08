package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type serviceStatus struct {
	Service string `json:"service"`
	Live    bool   `json:"live"`
	Ready   bool   `json:"ready"`
	Error   *struct {
		Code string `json:"code"`
	} `json:"error"`
}

type controllerProcess struct {
	address string
	command *exec.Cmd
	done    chan struct{}
	waitErr error
	once    sync.Once
	logPath string
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func buildCommands(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", directory+string(filepath.Separator),
		"./cmd/nexus-controller", "./cmd/nexus-worker", "./cmd/nexus")
	command.Dir = repositoryRoot(t)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build commands: %v\n%s", err, output)
	}
	return directory
}

func startController(t *testing.T, directory string) *controllerProcess {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	logPath := filepath.Join(t.TempDir(), "controller.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(filepath.Join(directory, "nexus-controller"), "--listen", address, "--shutdown-timeout", "2s")
	command.Stdout, command.Stderr = logFile, logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal(err)
	}
	process := &controllerProcess{address: "http://" + address, command: command, done: make(chan struct{}), logPath: logPath}
	go func() {
		process.waitErr = command.Wait()
		_ = logFile.Close()
		close(process.done)
	}()
	t.Cleanup(func() {
		if err := process.stop(); err != nil {
			t.Errorf("controller cleanup: %v", err)
		}
	})
	client := &http.Client{Timeout: 250 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-process.done:
			output, _ := os.ReadFile(logPath)
			t.Fatalf("controller exited at startup: %v\n%s", process.waitErr, output)
		default:
		}
		response, err := client.Get(process.address + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			return process
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("controller did not become live")
	return nil
}

func (process *controllerProcess) stop() error {
	process.once.Do(func() {
		select {
		case <-process.done:
			return
		default:
		}
		_ = process.command.Process.Signal(syscall.SIGTERM)
		select {
		case <-process.done:
		case <-time.After(5 * time.Second):
			_ = process.command.Process.Kill()
			<-process.done
		}
	})
	return process.waitErr
}

func runCommand(t *testing.T, directory, name string, arguments ...string) ([]byte, []byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(directory, name), arguments...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if ctx.Err() != nil {
		t.Fatalf("%s timed out: %v", name, ctx.Err())
	}
	return stdout.Bytes(), stderr.Bytes(), err
}

func TestExecutableControllerHTTPContract(t *testing.T) {
	directory := buildCommands(t)
	process := startController(t, directory)
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	for _, test := range []struct {
		method string
		path   string
		code   int
		error  string
	}{
		{http.MethodGet, "/healthz", 200, ""},
		{http.MethodGet, "/version", 200, ""},
		{http.MethodGet, "/api/v1/status", 200, ""},
		{http.MethodGet, "/readyz", 503, "not_ready"},
		{http.MethodPost, "/healthz", 405, "method_not_allowed"},
		{http.MethodPost, "/api/v1/jobs", 501, "not_implemented"},
		{http.MethodPost, "/api/v1/workers/enrollment-tokens", 501, "not_implemented"},
		{http.MethodPost, "/api/v1/artifacts", 501, "not_implemented"},
		{http.MethodGet, "/metrics", 501, "not_implemented"},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			const marker = "integration-request-content-must-not-be-reflected"
			request, err := http.NewRequestWithContext(t.Context(), test.method, process.address+test.path, strings.NewReader(marker))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", marker)
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != test.code || response.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("response=%d %q: %s", response.StatusCode, response.Header.Get("Content-Type"), body)
			}
			var status serviceStatus
			if err := json.Unmarshal(body, &status); err != nil {
				t.Fatal(err)
			}
			if status.Service != "nexus-controller" || !status.Live || status.Ready {
				t.Fatalf("invalid status: %+v", status)
			}
			if test.error == "" && status.Error != nil || test.error != "" && (status.Error == nil || status.Error.Code != test.error) {
				t.Fatalf("unexpected error contract: %s", body)
			}
			if response.Header.Get("Cache-Control") != "no-store" || bytes.Contains(body, []byte(marker)) {
				t.Fatalf("unsafe development response: %s", body)
			}
		})
	}
	if err := process.stop(); err != nil {
		t.Fatalf("graceful shutdown: %v", err)
	}
	logs, err := os.ReadFile(process.logPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(logs, []byte("integration-request-content-must-not-be-reflected")) {
		t.Fatal("request content appeared in logs")
	}
}

func TestExecutableCLIAndWorkerGuardrails(t *testing.T) {
	directory := buildCommands(t)
	process := startController(t, directory)
	stdout, stderr, err := runCommand(t, directory, "nexus", "status", "--controller", process.address)
	if err != nil {
		t.Fatalf("status CLI: %v\n%s", err, stderr)
	}
	var status serviceStatus
	if err := json.Unmarshal(stdout, &status); err != nil || !status.Live || status.Ready {
		t.Fatalf("CLI did not report actual development status: %s (%v)", stdout, err)
	}
	if _, stderr, err := runCommand(t, directory, "nexus", "status", "--controller", process.address, "--require-ready"); err == nil || !bytes.Contains(stderr, []byte("not ready")) {
		t.Fatalf("readiness gate must fail: err=%v, stderr=%s", err, stderr)
	}
	for _, test := range []struct {
		name    string
		command string
		args    []string
		success bool
	}{
		{"controller version", "nexus-controller", []string{"--version"}, true},
		{"worker configuration", "nexus-worker", []string{"--validate"}, true},
		{"worker start unavailable", "nexus-worker", nil, false},
		{"worker invalid identity", "nexus-worker", []string{"--validate", "--id", "../invalid"}, false},
		{"controller public bind refused", "nexus-controller", []string{"--validate", "--listen", "0.0.0.0:8090"}, false},
		{"remote CLI target refused", "nexus", []string{"status", "--controller", "http://192.0.2.1:8090"}, false},
		{"job submission unavailable", "nexus", []string{"submit"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr, err := runCommand(t, directory, test.command, test.args...)
			if (err == nil) != test.success {
				t.Fatalf("success=%v, err=%v, stdout=%s, stderr=%s", test.success, err, stdout, stderr)
			}
		})
	}
	if err := process.stop(); err != nil {
		t.Fatalf("stop controller: %v", err)
	}
	if _, _, err := runCommand(t, directory, "nexus", "status", "--controller", process.address, "--timeout", "250ms"); err == nil {
		t.Fatal("CLI succeeded against a stopped controller")
	}
}
