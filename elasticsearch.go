package elasticsearch

import (
	"crypto/x509"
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
	Client   Client
	prefix   string
	extended bool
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
	graphs := map[string]plugin.Graphs{
		"shards": {Label: label + " Shards", Unit: plugin.UnitInteger, Metrics: []plugin.Metrics{
			{Name: "active_primary_shards", Label: "active primary shards"},
			{Name: "active_shards", Label: "active shards", Stacked: true},
			{Name: "delayed_unassigned_shards", Label: "delayed unassigned shards", Stacked: true},
			{Name: "initializing_shards", Label: "initializing shards", Stacked: true},
			{Name: "relocating_shards", Label: "relocating shards", Stacked: true},
			{Name: "unassigned_shards", Label: "unassigned shards", Stacked: true},
		}},
	}
	if !p.extended {
		return graphs
	}
	graphs["availability"] = plugin.Graphs{Label: label + " Shard Availability", Unit: plugin.UnitPercentage, Metrics: []plugin.Metrics{
		{Name: "active_shards_percent_as_number", Label: "active shards"},
	}}
	graphs["nodes"] = plugin.Graphs{Label: label + " Nodes", Unit: plugin.UnitInteger, Metrics: []plugin.Metrics{
		{Name: "number_of_nodes", Label: "nodes"},
		{Name: "number_of_data_nodes", Label: "data nodes"},
	}}
	graphs["tasks"] = plugin.Graphs{Label: label + " Cluster Tasks", Unit: plugin.UnitInteger, Metrics: []plugin.Metrics{
		{Name: "number_of_pending_tasks", Label: "pending tasks"},
		{Name: "number_of_in_flight_fetch", Label: "in-flight fetches"},
	}}
	graphs["queue"] = plugin.Graphs{Label: label + " Queue Waiting Time", Unit: plugin.UnitMilliseconds, Metrics: []plugin.Metrics{
		{Name: "task_max_waiting_in_queue_millis", Label: "max waiting time"},
	}}
	return graphs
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
		extended = flag.Bool("extended", false, "Include shard availability, nodes, tasks and queue waiting time")
		timeout  = flag.Duration("timeout", 10*time.Second, "HTTP request timeout")
	)
	var roots *x509.CertPool
	flag.Func("ca-file", "PEM file of trusted CAs for HTTPS verification", func(path string) error {
		var err error
		roots, err = loadRootCAs(path)
		return err
	})
	flag.Parse()
	u, err := url.Parse(*endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		fmt.Fprintln(os.Stderr, "endpoint must be an HTTP or HTTPS URL without credentials, query or fragment")
		os.Exit(1)
	}
	if roots != nil && u.Scheme != "https" {
		fmt.Fprintln(os.Stderr, "-ca-file requires an HTTPS endpoint")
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
			rootCAs:  roots,
			username: *username,
			password: *password,
		},
		prefix:   *prefix,
		extended: *extended,
	}).Run()
}
