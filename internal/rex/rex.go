package rex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"rexpresence/internal/presence"
)

type sessionSnapshot struct {
	ID           string `json:"session_id"`
	Label        string `json:"label"`
	ActiveWindow string `json:"active_window_id"`
	Windows      []struct {
		ID           string `json:"window_id"`
		FocusedBlock string `json:"focused_block_id"`
	} `json:"windows"`
	Clients []struct {
		State string `json:"connection_state"`
		Info  struct {
			Kind string `json:"kind"`
		} `json:"info"`
	} `json:"clients"`
}

func (s sessionSnapshot) focused() string {
	active := false
	for _, c := range s.Clients {
		if c.Info.Kind != "cli" && (c.State == "" || c.State == "connected") {
			active = true
			break
		}
	}
	if active {
		for _, w := range s.Windows {
			if w.ID == s.ActiveWindow {
				return w.FocusedBlock
			}
		}
	}
	return ""
}

func label(name string) string {
	switch strings.ToLower(name) {
	case "nvim":
		return "Neovim"
	case "vim":
		return "Vim"
	case "vi":
		return "Vi"
	case "bash", "zsh", "fish", "sh", "dash", "nu", "pwsh":
		return "Shell"
	case "emacs":
		return "Emacs"
	case "helix", "hx":
		return "Helix"
	case "claude":
		return "Claude Code"
	case "codex":
		return "Codex"
	case "gemini":
		return "Gemini CLI"
	case "opencode":
		return "opencode"
	case "herdr":
		return "herdr"
	default:
		return "Terminal"
	}
}

type event struct {
	Type    string `json:"type"`
	Payload struct {
		SessionID string `json:"session_id"`
		Event     struct {
			Type    string `json:"type"`
			Payload struct {
				BlockID string `json:"block_id"`
				Creator string `json:"creator_name"`
				Name    string `json:"name"`
			} `json:"payload"`
		} `json:"event"`
	} `json:"payload"`
}

func (e event) relevant(session, block string) bool {
	if e.Type != "session_event" || e.Payload.SessionID != session {
		return false
	}
	switch e.Payload.Event.Type {
	case "active_window_changed":
		return true
	case "block_event":
		p := e.Payload.Event.Payload
		return p.BlockID == block && p.Creator == "com.superlogical.terminal" && (p.Name == "process_changed" || p.Name == "child_exited")
	}
	return false
}

type cli string

func findCLI() (cli, error) {
	path, err := exec.LookPath("rex")
	if err == nil || runtime.GOOS != "darwin" || !errors.Is(err, exec.ErrNotFound) {
		return cli(path), err
	}
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	for _, dir := range dirs {
		for _, app := range []string{"Rex.app", "Rex Beta.app"} {
			path := filepath.Join(dir, app, "Contents/Helpers/Rex Server.rex/Contents/MacOS/rex")
			if _, err := exec.LookPath(path); err == nil {
				return cli(path), nil
			}
		}
	}
	return "", errors.New("Rex CLI not found in PATH or inside Rex.app or Rex Beta.app in /Applications or ~/Applications")
}

func (c cli) command(ctx context.Context, server string, args ...string) *exec.Cmd {
	if server != "" {
		args = append([]string{"-S", server}, args...)
	}
	return exec.CommandContext(ctx, string(c), args...)
}

func (c cli) inspect(ctx context.Context, server, session string) (sessionSnapshot, error) {
	args := []string{"session", "inspect"}
	if session != "" {
		args = append(args, session)
	}
	args = append(args, "--json")
	cmd := c.command(ctx, server, args...)
	out, err := cmd.Output()
	if err != nil {
		return sessionSnapshot{}, fmt.Errorf("cannot resolve Rex session; choose one with -session (see rex ls): %w", err)
	}
	var s sessionSnapshot
	if err := json.Unmarshal(out, &s); err != nil || s.ID == "" {
		return sessionSnapshot{}, errors.New("invalid rex session response")
	}
	return s, nil
}

// process returns the label of the block's foreground program, its working
// directory, the home directory of the machine that runs it, and its pid.
func (c cli) process(ctx context.Context, server, session, block string) (name, cwd, home string, pid int) {
	cmd := c.command(ctx, server, "block", "call", "-s", session, "-b", block, "process")
	out, err := cmd.Output()
	if err != nil {
		return "Terminal", "", "", 0
	}
	var p struct {
		Foreground *struct {
			PID  int    `json:"pid"`
			Name string `json:"name"`
			Cwd  string `json:"cwd"`
		} `json:"foreground"`
		Home string `json:"home"`
	}
	if json.Unmarshal(out, &p) != nil || p.Foreground == nil {
		return "Terminal", "", "", 0
	}
	return label(p.Foreground.Name), p.Foreground.Cwd, p.Home, p.Foreground.PID
}

// AutoProject is the -project value that names the project after the focused
// terminal's working directory instead of a fixed alias.
const AutoProject = "auto"

// ProjectName names the project that holds dir: the top level of its Git
// repository, or else the directory itself. It returns "" for the home
// directory, the filesystem root, or an empty dir, so those share nothing.
// With local false, dir is on another machine and Git is not consulted.
func ProjectName(ctx context.Context, dir, home string, local bool) string {
	name, _ := projectName(ctx, dir, home, local)
	return name
}

// projectName is ProjectName that also reports whether the name came from a
// Git repository rather than a plain directory.
func projectName(ctx context.Context, dir, home string, local bool) (name string, git bool) {
	if dir == "" {
		return "", false
	}
	root := filepath.Clean(dir)
	if local {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--show-toplevel").Output(); err == nil {
			if top := strings.TrimSpace(string(out)); top != "" {
				root, git = filepath.Clean(top), true
			}
		}
	}
	if root == string(filepath.Separator) || (home != "" && root == filepath.Clean(home)) {
		return "", false
	}
	name = filepath.Base(root)
	if len(name) > 64 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", false
	}
	return name, git
}

func focusedSession(ctx context.Context) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	out, err := exec.CommandContext(ctx, "/usr/libexec/PlistBuddy", "-c", "Print :Workspace.lastFocusedSession", filepath.Join(home, "Library/Preferences/com.superlogical.rex.plist")).Output()
	if err != nil {
		return ""
	}
	var focus struct {
		SessionID string `json:"sessionID"`
	}
	if json.Unmarshal(out, &focus) != nil {
		return ""
	}
	return focus.SessionID
}

// Watch publishes the focused Rex activity until the event stream ends or ctx is canceled.
func Watch(ctx context.Context, server, session, project string, updates chan<- *presence.Activity, reportSession func(string)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c, err := findCLI()
	if err != nil {
		return err
	}
	followFocus := runtime.GOOS == "darwin" && server == "" && session == ""
	var s sessionSnapshot
	var events <-chan event
	var done <-chan error
	if !followFocus {
		s, err = c.inspect(ctx, server, session)
		if err != nil {
			return err
		}
		cmd := c.command(ctx, server, "events", "-s", s.ID, "--json")
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return fmt.Errorf("rex events: %w", err)
		}
		if err = cmd.Start(); err != nil {
			return fmt.Errorf("rex events: %w", err)
		}
		defer func() { cancel(); _ = cmd.Wait() }()
		eventStream := make(chan event)
		streamDone := make(chan error, 1)
		events, done = eventStream, streamDone
		go func() {
			scanner := bufio.NewScanner(pipe)
			scanner.Buffer(make([]byte, 4096), 4*1024*1024)
			for scanner.Scan() {
				var event event
				if json.Unmarshal(scanner.Bytes(), &event) != nil {
					continue
				}
				select {
				case eventStream <- event:
				case <-ctx.Done():
					return
				}
			}
			streamDone <- scanner.Err()
		}()
	}
	var current *presence.Activity
	var memory projectMemory
	var clock presenceClock
	queued := true
	block := ""
	refresh := func() error {
		id := s.ID
		if followFocus {
			id = focusedSession(ctx)
		}
		var snapshot sessionSnapshot
		var err error
		if id != "" {
			snapshot, err = c.inspect(ctx, server, id)
		}
		if followFocus && (id == "" || err != nil || snapshot.ID != id) {
			reportSession("")
			block = ""
			clock.gone(time.Now())
			if current != nil {
				current = nil
				queued = true
			}
			return nil
		}
		if err != nil {
			return err
		}
		name := snapshot.Label
		if name == "" {
			name = snapshot.ID
		}
		reportSession(name)
		block = snapshot.focused()
		if block != "" {
			details, cwd, home, pid := c.process(ctx, server, snapshot.ID, block)
			local := server == ""
			key := block
			herdrTab := ""
			image, badge, badgeText := "", "", ""
			if local && details == "herdr" {
				image, badge, badgeText = herdrImages()
				// Herdr runs its panes under its own server, so ask it what its focused pane holds.
				if pane, agentPID, ok := herdrFocus(ctx); ok {
					cwd, pid, key, herdrTab = pane.Cwd, agentPID, block+"/"+pane.ID, pane.Tab
					if pane.Agent != "" {
						agent := label(pane.Agent)
						if agent == "Terminal" {
							agent = pane.Agent
						}
						details = agent + " in herdr"
					}
				}
			}
			name := project
			if project == AutoProject && herdrTab != "" {
				// Inside Herdr, its tab names the work better than a directory does.
				name = herdrTab
			} else if project == AutoProject {
				var git bool
				name, git = projectName(ctx, cwd, home, local)
				if !git && local && pid > 0 {
					// Programs started outside a repository, such as agents, may still run their commands in one.
					if guess := memory.recall(key, pid, commandProject(ctx, pid, home), time.Now()); guess != "" {
						name = guess
					}
				}
			}
			started := clock.shown(time.Now())
			next := &presence.Activity{Details: details, Group: snapshot.Label, SessionID: snapshot.ID, Project: name, Started: started,
				Image: image, Badge: badge, BadgeText: badgeText}
			if current != nil && *current == *next {
				return nil
			}
			current = next
		} else {
			clock.gone(time.Now())
			if current == nil {
				return nil
			}
			current = nil
		}
		queued = true
		return nil
	}
	if err := refresh(); err != nil {
		return err
	}
	// Focus and client changes also fire for CLI inspections. Reconcile them without a feedback loop.
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		var out chan<- *presence.Activity
		if queued {
			out = updates
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := refresh(); err != nil {
				return err
			}
		case out <- current:
			queued = false
		case err := <-done:
			if err != nil {
				return fmt.Errorf("rex events: %w", err)
			}
			return errors.New("rex event stream ended")
		case event := <-events:
			if event.Type == "session_destroyed" && event.Payload.SessionID == s.ID {
				return errors.New("rex session ended")
			}
			if event.relevant(s.ID, block) {
				if err := refresh(); err != nil {
					return err
				}
			}
		}
	}
}
