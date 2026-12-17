package elasticsearch

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEndpoint(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/es/_cluster/health" {
			t.Error(r.URL.Path)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected credentials")
		}
		fmt.Fprint(w, validHealth)
	}))
	defer s.Close()
	for _, suffix := range []string{"/es", "/es/"} {
		if _, diag, code := runCLI(t, "-endpoint", s.URL+suffix); code != 0 {
			t.Fatal(diag)
		}
	}
	for _, endpoint := range []string{"", "http://", "ftp://example.org", "http://user@example.org", "https://example.org?q=1", "http://%"} {
		if out, diag, code := runCLI(t, "-endpoint", endpoint); code != 1 || out != "" || diag == "" {
			t.Fatal(endpoint)
		}
	}
}

func TestRequestTimeout(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
			fmt.Fprint(w, validHealth)
		}
	}))
	defer s.Close()
	for _, timeout := range []string{"0", "-1s", "50ms"} {
		if out, diag, code := runCLI(t, "-endpoint", s.URL, "-timeout", timeout); code != 1 || out != "" || diag == "" {
			t.Fatal(timeout)
		}
	}
}

func TestBasicAuth(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "test" || p != "test" {
			t.Error("missing basic auth")
		}
		fmt.Fprint(w, validHealth)
	}))
	defer s.Close()
	if _, diag, code := runCLI(t, "-endpoint", s.URL, "-username", "test", "-password", "test"); code != 0 {
		t.Fatal(diag)
	}
}
