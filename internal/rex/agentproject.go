package rex

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// proc is one row of the process table.
type proc struct {
	pid, ppid int
	age       time.Duration // time since the process started
	name      string        // executable base name, without a login shell's leading "-"
}

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "nu": true, "pwsh": true}

// parseElapsed reads ps's etime: [[dd-]hh:]mm:ss.
func parseElapsed(s string) (time.Duration, bool) {
	days := 0
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil {
			return 0, false
		}
		days, s = n, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	total := 0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, false
		}
		total = total*60 + n
	}
	return time.Duration(days*86400+total) * time.Second, true
}

// parseProcs reads `ps -Ao pid=,ppid=,etime=,comm=`.
func parseProcs(out []byte) []proc {
	var procs []proc
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		age, ok := parseElapsed(fields[2])
		if err1 != nil || err2 != nil || !ok {
			continue
		}
		// comm may contain spaces; it is the rest of the line.
		name := filepath.Base(strings.Join(fields[3:], " "))
		procs = append(procs, proc{pid: pid, ppid: ppid, age: age, name: strings.TrimPrefix(name, "-")})
	}
	return procs
}

// commandDescendants lists root's descendants that are shells or were started
// by one, youngest first. Programs such as coding agents run their commands
// through a shell, while long-lived helpers they start directly, such as MCP
// servers, are left out.
func commandDescendants(procs []proc, root int) []proc {
	children := map[int][]proc{}
	for _, p := range procs {
		if p.pid != p.ppid {
			children[p.ppid] = append(children[p.ppid], p)
		}
	}
	var found []proc
	type item struct {
		p          proc
		underShell bool
	}
	queue := []item{}
	for _, c := range children[root] {
		queue = append(queue, item{c, false})
	}
	seen := map[int]bool{root: true}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if seen[it.p.pid] {
			continue
		}
		seen[it.p.pid] = true
		eligible := it.underShell || shells[it.p.name]
		if eligible {
			found = append(found, it.p)
		}
		for _, c := range children[it.p.pid] {
			queue = append(queue, item{c, eligible})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].age < found[j].age })
	return found
}

// parseCwds reads `lsof -Fpn` output for the cwd descriptor.
func parseCwds(out []byte) map[int]string {
	cwds := map[int]string{}
	pid := 0
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 'n':
			if pid != 0 {
				cwds[pid] = line[1:]
			}
		}
	}
	return cwds
}

// maxProbed bounds how many descendants are looked up per refresh.
const maxProbed = 32

// commandProject guesses the project the program with the given pid works in
// from the working directories of the commands it runs. It returns "" when
// none of them is in a project.
func commandProject(ctx context.Context, pid int, home string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-Ao", "pid=,ppid=,etime=,comm=").Output()
	if err != nil {
		return ""
	}
	candidates := commandDescendants(parseProcs(out), pid)
	if len(candidates) == 0 {
		return ""
	}
	if len(candidates) > maxProbed {
		candidates = candidates[:maxProbed]
	}
	pids := make([]string, len(candidates))
	for i, c := range candidates {
		pids[i] = strconv.Itoa(c.pid)
	}
	// lsof exits 1 when some processes are already gone; the rest still print.
	out, _ = exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-p", strings.Join(pids, ","), "-Fpn").Output()
	cwds := parseCwds(out)
	// Prefer the youngest command in a Git repository; plain directories only
	// count when no command is in a repository.
	fallback := ""
	for _, c := range candidates {
		name, git := projectName(ctx, cwds[c.pid], home, true)
		if git {
			return name
		}
		if fallback == "" {
			fallback = name
		}
	}
	return fallback
}

// projectMemory keeps the project last seen in a block's commands, so the
// presence doesn't flicker back between commands.
type projectMemory struct {
	block, project string
	pid            int
	seen           time.Time
}

// rememberFor is how long a guessed project stays after its last command.
const rememberFor = 30 * time.Minute

func (m *projectMemory) recall(block string, pid int, guess string, now time.Time) string {
	if guess != "" {
		*m = projectMemory{block: block, project: guess, pid: pid, seen: now}
		return guess
	}
	if m.block == block && m.pid == pid && now.Sub(m.seen) < rememberFor {
		return m.project
	}
	return ""
}
