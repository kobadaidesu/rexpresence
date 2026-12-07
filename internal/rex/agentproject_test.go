package rex

import (
	"testing"
	"time"
)

func TestParseElapsed(t *testing.T) {
	cases := map[string]time.Duration{
		"00:05":       5 * time.Second,
		"01:02:03":    time.Hour + 2*time.Minute + 3*time.Second,
		"2-00:00:01":  48*time.Hour + time.Second,
		"10-10:10:10": 10*24*time.Hour + 10*time.Hour + 10*time.Minute + 10*time.Second,
	}
	for in, want := range cases {
		if got, ok := parseElapsed(in); !ok || got != want {
			t.Errorf("parseElapsed(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "5", "a:b", "1-2"} {
		if _, ok := parseElapsed(bad); ok {
			t.Errorf("parseElapsed(%q) succeeded", bad)
		}
	}
}

func TestCommandDescendantsSkipsDirectHelpers(t *testing.T) {
	out := []byte(`  100     1 01:00:00 /opt/homebrew/bin/claude
  101   100 59:00 /usr/local/bin/node
  102   101 58:00 /usr/bin/python3
  103   100 00:30 /bin/zsh
  104   103 00:29 /usr/local/go/bin/go
  105   100 00:05 -zsh
  200     1 00:01 /bin/zsh
`)
	got := commandDescendants(parseProcs(out), 100)
	var pids []int
	for _, p := range got {
		pids = append(pids, p.pid)
	}
	// The MCP-style helpers 101 and 102 are not under a shell; 200 is not a descendant.
	want := []int{105, 104, 103}
	if len(pids) != len(want) {
		t.Fatalf("descendants = %v, want %v", pids, want)
	}
	for i := range want {
		if pids[i] != want[i] {
			t.Fatalf("descendants = %v, want %v (youngest first)", pids, want)
		}
	}
}

func TestParseCwds(t *testing.T) {
	out := []byte("p103\nfcwd\nn/Users/me/src/app\np104\nfcwd\nn/Users/me/src/app/internal\n")
	got := parseCwds(out)
	if got[103] != "/Users/me/src/app" || got[104] != "/Users/me/src/app/internal" {
		t.Fatalf("parseCwds = %v", got)
	}
}

func TestProjectMemory(t *testing.T) {
	var m projectMemory
	now := time.Now()
	if got := m.recall("b1", 10, "", now); got != "" {
		t.Fatalf("empty memory recalled %q", got)
	}
	if got := m.recall("b1", 10, "app", now); got != "app" {
		t.Fatalf("guess not returned: %q", got)
	}
	if got := m.recall("b1", 10, "", now.Add(time.Minute)); got != "app" {
		t.Fatalf("memory lost between commands: %q", got)
	}
	if got := m.recall("b2", 10, "", now.Add(time.Minute)); got != "" {
		t.Fatalf("memory leaked to another block: %q", got)
	}
	if got := m.recall("b1", 11, "", now.Add(time.Minute)); got != "" {
		t.Fatalf("memory survived a restarted program: %q", got)
	}
	if got := m.recall("b1", 10, "", now.Add(rememberFor+time.Second)); got != "" {
		t.Fatalf("memory did not expire: %q", got)
	}
}

func TestParseHerdrSnapshot(t *testing.T) {
	out := []byte(`{"id":"x","result":{"type":"snapshot","snapshot":{
		"focused_pane_id":"w1:p2",
		"panes":[{"pane_id":"w1:p1","tab_id":"w1:t1","cwd":"/a"},{"pane_id":"w1:p2","tab_id":"w1:t2","cwd":"/home/me","foreground_cwd":"/home/me/src/app"}],
		"tabs":[{"tab_id":"w1:t1","label":"1","number":1},{"tab_id":"w1:t2","label":"metheus","number":2}],
		"agents":[{"agent":"codex","pane_id":"w1:p1"},{"agent":"claude","pane_id":"w1:p2"}]}}}`)
	pane, ok := parseHerdrSnapshot(out)
	if !ok || pane.ID != "w1:p2" || pane.Cwd != "/home/me/src/app" || pane.Agent != "claude" || pane.Tab != "metheus" {
		t.Fatalf("parseHerdrSnapshot = %+v, %v", pane, ok)
	}
	if _, ok := parseHerdrSnapshot([]byte(`{"result":{"snapshot":{"focused_pane_id":"gone","panes":[]}}}`)); ok {
		t.Fatal("a missing focused pane was accepted")
	}
}

func TestParseHerdrAgentPID(t *testing.T) {
	out := []byte(`{"result":{"process_info":{"foreground_processes":[{"name":"python3.10","pid":7},{"name":"claude","pid":42}]}}}`)
	if got := parseHerdrAgentPID(out, "claude"); got != 42 {
		t.Fatalf("pid = %d, want 42", got)
	}
	if got := parseHerdrAgentPID(out, "codex"); got != 0 {
		t.Fatalf("pid = %d, want 0", got)
	}
}

func TestParseHerdrSnapshotSkipsNumberedTabs(t *testing.T) {
	out := []byte(`{"result":{"snapshot":{"focused_pane_id":"w1:p1",
		"panes":[{"pane_id":"w1:p1","tab_id":"w1:t1","cwd":"/a"}],
		"tabs":[{"tab_id":"w1:t1","label":"3","number":3}]}}}`)
	if pane, ok := parseHerdrSnapshot(out); !ok || pane.Tab != "" {
		t.Fatalf("a default numbered tab was shared: %+v, %v", pane, ok)
	}
}
