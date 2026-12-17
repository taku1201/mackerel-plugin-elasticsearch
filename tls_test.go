package elasticsearch

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCAFile(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, validHealth) })
	server := httptest.NewTLSServer(handler)
	defer server.Close()

	// 接続先の IP アドレスを含まない証明書を用意する。
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"other.invalid"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	other := httptest.NewUnstartedServer(handler)
	other.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	other.StartTLS()
	defer other.Close()
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	trusted := write("trusted.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	unrelated := write("other.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	invalid := write("invalid.pem", []byte("invalid"))
	for _, tc := range []struct{ name, url, path, wantError string }{
		{"default", other.URL, "", ""},
		{"trusted", server.URL, trusted, ""},
		{"untrusted", server.URL, unrelated, "x509:"},
		{"wrong host", other.URL, unrelated, "x509:"},
		{"http", "http://localhost:9200", trusted, "requires an HTTPS endpoint"},
		{"invalid", server.URL, invalid, "no valid PEM"},
		{"missing", server.URL, filepath.Join(dir, "missing"), "read CA file"},
		{"empty", server.URL, "", "read CA file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"-endpoint", tc.url}
			if tc.name != "default" {
				args = append(args, "-ca-file", tc.path)
			}
			out, diag, code := runCLI(t, args...)
			if tc.wantError == "" {
				if code != 0 || !strings.Contains(out, "elasticsearch.shards.") {
					t.Fatal(code, out, diag)
				}
			} else if code == 0 || out != "" || !strings.Contains(diag, tc.wantError) {
				t.Fatal(code, out, diag)
			}
		})
	}
}
