package elasticsearch

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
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

type ElasticsearchClientMock struct {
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
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	return body, nil
}

func (c *ElasticsearchClientMock) GetClusterHealth() ([]byte, error) {
	if strings.Contains(c.endpoint, "fail") {
		err := errors.New("error")
		return nil, err
	}
	res := []byte(`{"active_primary_shards":1,"active_shards_percent_as_number":100,"active_shards":1,"delayed_unassigned_shards":0,"initializing_shards":0,"number_of_data_nodes":1,"number_of_in_flight_fetch":0,"number_of_nodes":1,"number_of_pending_tasks":0,"relocating_shards":0,"task_max_waiting_in_queue_millis":0,"unassigned_shards":0}`)
	return res, nil
}
