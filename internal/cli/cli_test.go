package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/controller"
)

func TestCLIRealStatus(t *testing.T) {
	s := httptest.NewServer(controller.Handler())
	defer s.Close()
	var out, errs bytes.Buffer
	if code := Run(context.Background(), []string{"status", "--controller", s.URL}, &out, &errs); code != 0 {
		t.Fatalf("%d %s", code, errs.String())
	}
	var result controller.Status
	if json.Unmarshal(out.Bytes(), &result) != nil || result.Ready || !result.Live {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := Run(context.Background(), []string{"status", "--controller", s.URL, "--require-ready"}, &out, &errs); code == 0 {
		t.Fatal("not-ready succeeded")
	}
}

func TestFailureModes(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"malformed": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{"))
		},
		"missing": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"service":"nexus-controller","version":"dev","status":"development"}`))
		},
		"large": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(strings.Repeat("x", MaxResponseBytes+1)))
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "http://192.0.2.1:8090", 302) },
		"timeout":  func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
		"503": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(503)
			_ = json.NewEncoder(w).Encode(controller.DevelopmentStatus())
		},
		"not-json": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>unavailable</html>")) },
	} {
		t.Run(name, func(t *testing.T) {
			s := httptest.NewServer(handler)
			defer s.Close()
			if _, err := FetchStatus(context.Background(), s.URL, 100*time.Millisecond); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
	s := httptest.NewServer(controller.Handler())
	s.Close()
	if _, err := FetchStatus(context.Background(), s.URL, time.Second); err == nil {
		t.Fatal("unreachable succeeded")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FetchStatus(ctx, s.URL, time.Second); err == nil {
		t.Fatal("cancelled request succeeded")
	}
	for _, args := range [][]string{{"submit"}, {"version", "extra"}, {"status", "--bad"}, {"status", "--timeout", "0s"}, {"status", "--controller", "http://user:do-not-print@127.0.0.1:8090"}} {
		var out, errs bytes.Buffer
		if Run(context.Background(), args, &out, &errs) == 0 {
			t.Fatal("invalid command succeeded")
		}
		if !json.Valid(errs.Bytes()) || strings.Contains(errs.String(), "do-not-print") {
			t.Fatal("non-JSON or secret-bearing error")
		}
	}
}
