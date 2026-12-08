package controller

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"testing"

	"github.com/Aaryan-MK7/Nexus/internal/config"
)

func TestErrorStatusAndVersionContracts(t *testing.T) {
	for _, path := range []string{"/version", "/readyz", "/api/v1/jobs"} {
		response := httptest.NewRecorder()
		Handler().ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		var status Status
		if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if path == "/version" && (response.Code != 200 || status.Version != Version) {
			t.Fatal("version is not available")
		}
		if status.Error != nil && status.Status != status.Error.Code {
			t.Fatalf("status contradicts error: %+v", status)
		}
	}
}

func TestNilLoggerFailsAndClosesListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := Serve(context.Background(), listener, config.Default(), nil); err == nil {
		t.Fatal("nil logger accepted")
	}
	if connection, err := listener.Accept(); err == nil {
		_ = connection.Close()
		t.Fatal("listener survived validation failure")
	}
}
