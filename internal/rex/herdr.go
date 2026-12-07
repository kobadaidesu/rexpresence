package rex

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"time"
)

// DefaultHerdrLogo is Herdr's own logo, published in its repository.
const DefaultHerdrLogo = "https://raw.githubusercontent.com/herdrdev/herdr/master/assets/logo.png"

// HerdrLogo is the image used for Herdr.
var HerdrLogo = DefaultHerdrLogo

// HerdrIcon says how to show Herdr's logo: "badge" over the corner of the
// usual logo or "logo" in its place while a Herdr pane is focused, or
// whatever is focused with "always" (as a badge) and "logo-always", or "off".
var HerdrIcon = "badge"

// herdrImages returns the image and badge to publish, given whether a Herdr
// pane is focused.
func herdrImages(inHerdr bool) (image, badge, badgeText string) {
	switch {
	case HerdrIcon == "always", HerdrIcon == "badge" && inHerdr:
		return "", HerdrLogo, "herdr"
	case HerdrIcon == "logo-always", HerdrIcon == "logo" && inHerdr:
		return HerdrLogo, "", ""
	}
	return "", "", ""
}

// herdrPane is the focused pane of a local Herdr session, as its snapshot
// reports it.
type herdrPane struct {
	ID    string
	Cwd   string
	Agent string // the agent Herdr detected in the pane, such as claude, or ""
	Tab   string // the label of the pane's tab, or "" while it has Herdr's default number
}

// parseHerdrSnapshot finds the focused pane in `herdr api snapshot` output.
func parseHerdrSnapshot(out []byte) (herdrPane, bool) {
	var reply struct {
		Result struct {
			Snapshot struct {
				FocusedPane string `json:"focused_pane_id"`
				Panes       []struct {
					ID            string `json:"pane_id"`
					Tab           string `json:"tab_id"`
					Cwd           string `json:"cwd"`
					ForegroundCwd string `json:"foreground_cwd"`
				} `json:"panes"`
				Tabs []struct {
					ID     string `json:"tab_id"`
					Label  string `json:"label"`
					Number int    `json:"number"`
				} `json:"tabs"`
				Agents []struct {
					Agent string `json:"agent"`
					Pane  string `json:"pane_id"`
				} `json:"agents"`
			} `json:"snapshot"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &reply) != nil {
		return herdrPane{}, false
	}
	s := reply.Result.Snapshot
	if s.FocusedPane == "" {
		return herdrPane{}, false
	}
	pane := herdrPane{ID: s.FocusedPane}
	found := false
	tab := ""
	for _, p := range s.Panes {
		if p.ID == s.FocusedPane {
			pane.Cwd = p.ForegroundCwd
			if pane.Cwd == "" {
				pane.Cwd = p.Cwd
			}
			tab = p.Tab
			found = true
			break
		}
	}
	for _, t := range s.Tabs {
		// Herdr names a new tab after its number; that says nothing worth sharing.
		if t.ID == tab && t.Label != "" && t.Label != strconv.Itoa(t.Number) {
			pane.Tab = t.Label
			break
		}
	}
	for _, a := range s.Agents {
		if a.Pane == s.FocusedPane {
			pane.Agent = a.Agent
			break
		}
	}
	return pane, found
}

// parseHerdrAgentPID finds the pid of the named program among a pane's
// foreground processes in `herdr pane process-info` output.
func parseHerdrAgentPID(out []byte, agent string) int {
	var reply struct {
		Result struct {
			Info struct {
				Processes []struct {
					Name string `json:"name"`
					PID  int    `json:"pid"`
				} `json:"foreground_processes"`
			} `json:"process_info"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &reply) != nil {
		return 0
	}
	for _, p := range reply.Result.Info.Processes {
		if p.Name == agent {
			return p.PID
		}
	}
	return 0
}

// herdrFocus reports what the focused pane of the local Herdr session is
// doing: a label for its agent, if any, its project, and the pid of its agent.
// It reports ok false when Herdr can't be asked.
func herdrFocus(ctx context.Context) (pane herdrPane, agentPID int, ok bool) {
	path, err := exec.LookPath("herdr")
	if err != nil {
		return herdrPane{}, 0, false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "api", "snapshot").Output()
	if err != nil {
		return herdrPane{}, 0, false
	}
	pane, ok = parseHerdrSnapshot(out)
	if !ok {
		return herdrPane{}, 0, false
	}
	if pane.Agent != "" {
		if out, err := exec.CommandContext(ctx, path, "pane", "process-info", "--pane", pane.ID).Output(); err == nil {
			agentPID = parseHerdrAgentPID(out, pane.Agent)
		}
	}
	return pane, agentPID, true
}
