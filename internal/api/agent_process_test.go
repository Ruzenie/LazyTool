package api

import (
	"encoding/json"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
)

func TestProcessCandidateScore(t *testing.T) {
	c := processControlCandidate{Name: "Chrome", BundleID: "com.google.chrome", Command: "/usr/bin/helper", Args: "--profile"}
	cases := []struct {
		query string
		want  int
	}{
		{"chrome", 100}, // name 小写后精确匹配
		{"chr", 90},     // name 包含 query
		{"google", 72},  // bundleID 包含 query
		{"helper", 55},  // command 包含 query
		{"profile", 45}, // args 包含 query
		{"nomatch", 0},
	}
	for _, tc := range cases {
		if got := processCandidateScore(c, tc.query); got != tc.want {
			t.Errorf("score(%q)=%d want %d", tc.query, got, tc.want)
		}
	}
}

func TestProcessControlQuery(t *testing.T) {
	if got := processControlQuery("帮我关闭 Chrome"); got != "Chrome" {
		t.Errorf("processControlQuery=%q want %q", got, "Chrome")
	}
}

func makeDevice(id, name string) core.Device {
	meta, _ := json.Marshal(map[string]any{
		"Apps": []map[string]any{
			{"Name": "Chrome", "BundleID": "com.google.chrome", "PID": 1001},
		},
		"Processes": []map[string]any{
			{"Name": "node", "PID": 2002, "Kind": "agent"},
		},
	})
	return core.Device{ID: id, Name: name, Meta: string(meta)}
}

func TestFindProcessControlCandidates(t *testing.T) {
	devices := []core.Device{makeDevice("local-mac", "Mac")}
	got := findProcessControlCandidates(devices, "chrome")
	if len(got) == 0 {
		t.Fatal("expected at least one candidate")
	}
	if got[0].Name != "Chrome" {
		t.Errorf("top candidate=%q want Chrome", got[0].Name)
	}
	if empty := findProcessControlCandidates(devices, "doesnotexist"); len(empty) != 0 {
		t.Errorf("expected no candidates, got %#v", empty)
	}
}

func TestFindCandidateByPID(t *testing.T) {
	devices := []core.Device{makeDevice("local-mac", "Mac")}
	c, ok := findCandidateByPID(devices, 2002)
	if !ok || c.Name != "node" {
		t.Fatalf("findCandidateByPID(2002)=%#v ok=%v", c, ok)
	}
	if _, ok := findCandidateByPID(devices, 9999); ok {
		t.Error("expected miss for unknown pid")
	}
}

