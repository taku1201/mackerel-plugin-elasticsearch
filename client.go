package elasticsearch

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type Client interface {
	GetClusterHealth() ([]byte, error)
}

type ElasticsearchClient struct {
	timeout  time.Duration
	rootCAs  *x509.CertPool
	endpoint string
	username string
	password string
}

func (c *ElasticsearchClient) GetClusterHealth() ([]byte, error) {
	client := &http.Client{
		Timeout:       c.timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:            c.rootCAs,
				InsecureSkipVerify: c.rootCAs == nil, // CA 未指定時のみ従来の挙動を維持する。
			},
		},
	}
	req, err := http.NewRequest(http.MethodGet, c.endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create cluster health request: %w", err)
	}
	if c.username != "" || c.password != "" {
		req.SetBasicAuth(c.username, c.password)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cluster health: HTTP %d", res.StatusCode)
	}
	return io.ReadAll(res.Body)
}

func loadRootCAs(path string) (*x509.CertPool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read CA file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("CA file contains no valid PEM certificates")
	}
	return roots, nil
}
