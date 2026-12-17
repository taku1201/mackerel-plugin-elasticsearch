package elasticsearch

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"time"

	plugin "github.com/mackerelio/go-mackerel-plugin"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

type ElasticsearchPlugin struct {
	Client Client
	prefix string
}

func (p ElasticsearchPlugin) FetchMetrics() (map[string]float64, error) {
	body, err := p.Client.GetClusterHealth()
	if err != nil {
		return nil, fmt.Errorf("fetch cluster health: %w", err)
	}
	return decodeMetrics(body, p.GraphDefinition())
}

func decodeMetrics(body []byte, graphs map[string]plugin.Graphs) (map[string]float64, error) {
	var fields map[string]*json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, fmt.Errorf("decode cluster health: %w", err)
	}

	var health ClusterHealth
	if err := json.Unmarshal(body, &health); err != nil {
		return nil, fmt.Errorf("decode cluster health: %w", err)
	}
	if health.TimedOut {
		return nil, fmt.Errorf("cluster health timed out")
	}
	values := health.metrics()
	for _, graph := range graphs {
		for _, metric := range graph.Metrics {
			raw := fields[metric.Name]
			if raw == nil {
				return nil, fmt.Errorf("missing or null metric: %s", metric.Name)
			}
			if _, ok := values[metric.Name]; !ok {
				return nil, fmt.Errorf("unknown metric: %s", metric.Name)
			}
		}
	}
	return values, nil
}

func (p ElasticsearchPlugin) GraphDefinition() map[string]plugin.Graphs {
	label := cases.Title(language.Und).String(p.MetricKeyPrefix())
	return map[string]plugin.Graphs{
		"shards": {Label: label + " Shards", Unit: "integer", Metrics: []plugin.Metrics{
			{Name: "active_primary_shards", Label: "active primary shards"},
			{Name: "active_shards", Label: "active shards", Stacked: true},
			{Name: "delayed_unassigned_shards", Label: "delayed unassigned shards", Stacked: true},
			{Name: "initializing_shards", Label: "initializing shards", Stacked: true},
			{Name: "relocating_shards", Label: "relocating shards", Stacked: true},
			{Name: "unassigned_shards", Label: "unassigned shards", Stacked: true},
		}},
	}
}

func (p ElasticsearchPlugin) MetricKeyPrefix() string {
	if p.prefix == "" {
		return "elasticsearch"
	}
	return p.prefix
}

func Do() {
	var (
		prefix   = flag.String("metric-key-prefix", "", "Metric key prefix")
		endpoint = flag.String("endpoint", "", "endpoint of Elasticsearch")
		username = flag.String("username", "", "username of Elasticsearch")
		password = flag.String("password", "", "password of Elasticsearch")
	)
	timeout := flag.Duration("timeout", 10*time.Second, "HTTP request timeout")
	flag.Parse()
	u, err := url.Parse(*endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		fmt.Fprintln(os.Stderr, "endpoint must be an HTTP or HTTPS URL without credentials, query or fragment")
		os.Exit(1)
	}
	if *timeout <= 0 {
		fmt.Fprintln(os.Stderr, "timeout must be positive")
		os.Exit(1)
	}
	plugin.NewMackerelPlugin(&ElasticsearchPlugin{
		Client: &ElasticsearchClient{
			endpoint: u.JoinPath("_cluster", "health").String(),
			timeout:  *timeout,
			username: *username,
			password: *password,
		},
		prefix: *prefix,
	}).Run()
}
