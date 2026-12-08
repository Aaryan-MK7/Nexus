package config

import (
	"testing"
	"time"
)

func TestLoopbackOnly(t *testing.T) {
	for _, address := range []string{"127.0.0.1:8090", "[::1]:8090", "127.0.0.2:1"} {
		if err := LoopbackAddress(address); err != nil {
			t.Fatalf("%s: %v", address, err)
		}
	}
	for _, address := range []string{"0.0.0.0:8090", ":8090", "[::]:8090", "192.168.1.1:8090", "localhost:8090", "127.0.0.1:0", "127.0.0.1:65536", "[::1%lo0]:8090"} {
		if LoopbackAddress(address) == nil {
			t.Fatalf("accepted %s", address)
		}
	}
	cfg := Default()
	if cfg.Validate() != nil {
		t.Fatal("defaults invalid")
	}
	for _, duration := range []time.Duration{0, -1, 31 * time.Second} {
		cfg.ShutdownTimeout = duration
		if cfg.Validate() == nil {
			t.Fatal("invalid shutdown bound")
		}
	}
}

func TestControllerURL(t *testing.T) {
	for _, raw := range []string{DefaultController, "http://[::1]:8090/"} {
		if _, err := ControllerURL(raw); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{"https://127.0.0.1:8090", "http://localhost:8090", "http://127.0.0.1:8090/jobs", "http://127.0.0.1:8090?token=redacted", "http://user@127.0.0.1:8090", "http://127.0.0.1:8090/#x", "http://192.0.2.1:80"} {
		if _, err := ControllerURL(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
