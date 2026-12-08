// Package cli implements read-only bounded controller inspection.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/config"
	"github.com/Aaryan-MK7/Nexus/internal/controller"
)

const MaxResponseBytes = 64 * 1024

func FetchStatus(ctx context.Context, address string, timeout time.Duration) (controller.Status, error) {
	var result controller.Status
	u, err := config.ControllerURL(address)
	if err != nil {
		return result, err
	}
	if timeout <= 0 || timeout > 30*time.Second {
		return result, errors.New("timeout must be within (0, 30s]")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	u.Path = "/api/v1/status"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return result, errors.New("could not build status request")
	}
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            (&net.Dialer{Timeout: timeout}).DialContext,
		ResponseHeaderTimeout:  timeout,
		MaxResponseHeaderBytes: 16 * 1024,
		DisableKeepAlives:      true,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("controller redirects are not permitted")
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return result, errors.New("controller request failed (unreachable, cancelled, timed out, or redirected)")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return result, errors.New("could not read controller response")
	}
	if len(body) > MaxResponseBytes {
		return result, errors.New("controller response exceeds 64 KiB")
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return result, errors.New("controller response is not JSON")
	}
	// Pointer booleans detect missing fields instead of mistaking them for false.
	var wire struct {
		Service string               `json:"service"`
		Version string               `json:"version"`
		Live    *bool                `json:"live"`
		Ready   *bool                `json:"ready"`
		Status  string               `json:"status"`
		Error   *controller.APIError `json:"error"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return result, errors.New("invalid controller JSON")
	}
	if wire.Service != controller.Service || wire.Version == "" || wire.Live == nil || wire.Ready == nil || wire.Status == "" {
		return result, errors.New("incomplete or unexpected controller status")
	}
	result = controller.Status{Service: wire.Service, Version: wire.Version, Live: *wire.Live, Ready: *wire.Ready, Status: wire.Status, Error: wire.Error}
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("controller returned HTTP %d", resp.StatusCode)
	}
	if wire.Error != nil || !result.Live {
		return result, errors.New("controller reported an unhealthy status")
	}
	return result, nil
}

type failure struct {
	Service string              `json:"service"`
	Version string              `json:"version"`
	Live    bool                `json:"live"`
	Ready   bool                `json:"ready"`
	Status  string              `json:"status"`
	Error   controller.APIError `json:"error"`
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		_ = json.NewEncoder(stderr).Encode(failure{
			Service: "nexus-cli", Version: controller.Version, Status: "error",
			Error: controller.APIError{Code: "command_failed", Message: err.Error()},
		})
		return 1
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintln(stdout, "Usage: nexus status [--controller http://127.0.0.1:8090] [--timeout 3s] [--require-ready]\n       nexus version\nRead-only development CLI; submission, cancellation and workers are not implemented.")
		if err != nil {
			return 1
		}
		return 0
	}
	switch args[0] {
	case "version":
		if len(args) != 1 {
			return fail(errors.New("version accepts no arguments"))
		}
		if _, err := fmt.Fprintln(stdout, controller.Version); err != nil {
			return 1
		}
		return 0
	case "status":
		flags := flag.NewFlagSet("status", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		address := flags.String("controller", config.DefaultController, "literal-loopback controller URL")
		timeout := flags.Duration("timeout", 3*time.Second, "request deadline (max 30s)")
		requireReady := flags.Bool("require-ready", false, "return nonzero when not ready")
		if err := flags.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				_, _ = fmt.Fprintln(stdout, "Usage: nexus status [--controller http://127.0.0.1:8090] [--timeout 3s] [--require-ready]")
				return 0
			}
			return fail(errors.New("invalid status flags; use nexus status --help"))
		}
		if flags.NArg() != 0 {
			return fail(errors.New("status accepts no positional arguments"))
		}
		status, err := FetchStatus(ctx, *address, *timeout)
		if err != nil {
			return fail(err)
		}
		if err := json.NewEncoder(stdout).Encode(status); err != nil {
			return fail(errors.New("could not write status"))
		}
		if *requireReady && !status.Ready {
			return fail(errors.New("controller is live but product functionality is not ready"))
		}
		return 0
	default:
		return fail(errors.New("unsupported command; use nexus help (job and worker actions are not implemented)"))
	}
}
