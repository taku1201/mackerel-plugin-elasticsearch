package elasticsearch

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client interface {
	GetClusterHealth() ([]byte, error)
}

type ElasticsearchClient struct {
	timeout  time.Duration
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
				InsecureSkipVerify: true,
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
