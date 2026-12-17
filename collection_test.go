package elasticsearch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	plugin "github.com/mackerelio/go-mackerel-plugin"
)

const validHealth = `{"status":"red","active_primary_shards":1,"active_shards":2,"delayed_unassigned_shards":0,"initializing_shards":3,"relocating_shards":4,"unassigned_shards":5}`

func TestPluginProcess(t *testing.T) {
	if os.Getenv("ES_TEST_CLI") != "1" {
		return
	}
	os.Args = append(os.Args[:1], os.Args[3:]...)
	Do()
	os.Exit(0)
}

func runCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return runWithMeta(t, "", args...)
}

func runWithMeta(t *testing.T, meta string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestPluginProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "ES_TEST_CLI=1", "MACKEREL_AGENT_PLUGIN_META="+meta)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

func TestCollectionFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"unauthorized", 401, validHealth}, {"unavailable", 503, validHealth}, {"invalid", 200, "broken"}, {"null", 200, "null"},
		{"missing", 200, strings.Replace(validHealth, `"unassigned_shards":5`, `"other":0`, 1)},
		{"null shard", 200, strings.Replace(validHealth, `"active_shards":2`, `"active_shards":null`, 1)},
		{"timeout", 200, strings.Replace(validHealth, "{", `{"timed_out":true,`, 1)},
		{"disconnected", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
			defer s.Close()
			if tc.status == 0 {
				s.Close()
			}
			out, diag, code := runCLI(t, "-endpoint", s.URL)
			if code != 1 || out != "" || diag == "" || strings.Contains(diag, "panic:") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out, diag)
			}
		})
	}
}

func TestShardOutput(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, validHealth) }))
	defer s.Close()
	for _, prefix := range []string{"", "custom"} {
		out, diag, code := runCLI(t, "-endpoint", s.URL, "-metric-key-prefix", prefix)
		if code != 0 || diag != "" {
			t.Fatalf("exit=%d stderr=%s", code, diag)
		}
		if prefix == "" {
			prefix = "elasticsearch"
		}
		want := map[string]string{"active_primary_shards": "1", "active_shards": "2", "delayed_unassigned_shards": "0", "initializing_shards": "3", "relocating_shards": "4", "unassigned_shards": "5"}
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			fields := strings.Fields(line)
			base := prefix + ".shards."
			if len(fields) != 3 || !strings.HasPrefix(fields[0], base) {
				t.Fatal(line)
			}
			key := strings.TrimPrefix(fields[0], base)
			if want[key] != fields[1] {
				t.Fatalf("unexpected metric %q", line)
			}
			delete(want, key)
		}
		if len(want) != 0 {
			t.Fatal(want)
		}
	}
}

func TestMetadata(t *testing.T) {
	out, diag, code := runWithMeta(t, "1", "-endpoint", "http://localhost:1", "-metric-key-prefix", "custom")
	header, data, ok := strings.Cut(out, "\n")
	if !ok || code != 0 || header != "# mackerel-agent-plugin" {
		t.Fatal(out, diag)
	}
	var def plugin.GraphDef
	if err := json.Unmarshal([]byte(data), &def); err != nil {
		t.Fatal(err)
	}
	g := def.Graphs["custom.shards"]
	if len(def.Graphs) != 1 || len(g.Metrics) != 6 || g.Unit != "integer" || g.Label != "Custom Shards" {
		t.Fatal(def)
	}
	for i, m := range g.Metrics {
		if m.Stacked != (i != 0) || m.Diff {
			t.Fatal(m)
		}
	}
}
