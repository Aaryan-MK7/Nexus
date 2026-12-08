package controller

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/config"
	"github.com/Aaryan-MK7/Nexus/internal/telemetry"
)

func TestStatusAndUnsupportedRoutes(t *testing.T) {
	for _, test := range []struct {
		method, path string
		code         int
		errorCode    string
	}{
		{"GET", "/healthz", 200, ""}, {"GET", "/api/v1/status", 200, ""},
		{"GET", "/readyz", 503, "not_ready"}, {"POST", "/healthz", 405, "method_not_allowed"},
		{"POST", "/api/v1/jobs", 501, "not_implemented"}, {"DELETE", "/whatever", 501, "not_implemented"},
		{"GET", "/metrics", 501, "not_implemented"},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			Handler().ServeHTTP(w, httptest.NewRequest(test.method, test.path, nil))
			var status Status
			if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
				t.Fatal(err)
			}
			if w.Code != test.code || status.Service != Service || status.Version != Version || !status.Live || status.Ready {
				t.Fatalf("%d %+v", w.Code, status)
			}
			if test.errorCode != "" && (status.Error == nil || status.Error.Code != test.errorCode) {
				t.Fatalf("%+v", status)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cacheable")
			}
		})
	}
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/readyz", nil))
	if w.Code != 503 || w.Body.Len() != 0 {
		t.Fatal("HEAD semantics")
	}
}

func TestServeCancellation(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, listener, config.Default(), telemetry.New(io.Discard)) }()
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get("http://" + listener.Addr().String() + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 503 {
		t.Fatal(resp.Status)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	if conn, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("listener remained open")
	}
}
