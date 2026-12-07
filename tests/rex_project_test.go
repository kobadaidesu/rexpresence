package integration_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"rexpresence/internal/rex"
)

func TestProjectNameUsesGitTopLevel(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	repo := filepath.Join(home, "src", "my-app")
	sub := filepath.Join(repo, "internal", "server")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	ctx := context.Background()
	for _, dir := range []string{repo, sub} {
		if got := rex.ProjectName(ctx, dir, home, true); got != "my-app" {
			t.Errorf("ProjectName(%q) = %q, want my-app", dir, got)
		}
	}
}

func TestProjectNameOutsideGit(t *testing.T) {
	home := t.TempDir()
	plain := filepath.Join(home, "notes")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cases := []struct {
		dir   string
		local bool
		want  string
	}{
		{plain, true, "notes"},
		{plain + "/", true, "notes"},
		{"/remote/work/api", false, "api"},
		{home, true, ""},
		{"/", true, ""},
		{"", true, ""},
	}
	for _, c := range cases {
		if got := rex.ProjectName(ctx, c.dir, home, c.local); got != c.want {
			t.Errorf("ProjectName(%q, local=%v) = %q, want %q", c.dir, c.local, got, c.want)
		}
	}
}
