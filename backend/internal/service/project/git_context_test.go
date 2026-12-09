package project_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/service/project"
)

func TestAdd_CancelsGitLookups(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake git uses a POSIX shell")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		"rev-parse --show-toplevel",
		"symbolic-ref --short refs/remotes/origin/HEAD",
		"symbolic-ref --short HEAD",
		"remote get-url origin",
	} {
		t.Run(command, func(t *testing.T) {
			manager := newManager(t)
			repo := gitRepo(t)
			bin := t.TempDir()
			started := filepath.Join(bin, "started")
			script := `#!/bin/sh
args="$3 $4"
if [ "$#" -gt 4 ]; then args="$args $5"; fi
if [ "$args" = "$PROJECT_TEST_GIT_COMMAND" ]; then
    : > "$PROJECT_TEST_GIT_STARTED"
    exec sleep 3
fi
exec "$PROJECT_TEST_REAL_GIT" "$@"
`
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("PROJECT_TEST_REAL_GIT", realGit)
			t.Setenv("PROJECT_TEST_GIT_COMMAND", command)
			t.Setenv("PROJECT_TEST_GIT_STARTED", started)

			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			start := time.Now()
			_, err := manager.Add(ctx, project.AddInput{Path: repo})
			elapsed := time.Since(start)
			if _, err := os.Stat(started); err != nil {
				t.Fatalf("git lookup was not started: %v", err)
			}
			if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Fatalf("context error = %v, want deadline exceeded", ctx.Err())
			}
			if err == nil {
				t.Fatal("Add succeeded after its context expired")
			}
			if elapsed > 2*time.Second {
				t.Fatalf("git lookup ignored the request deadline: Add took %s", elapsed)
			}
			t.Logf("cancelled blocked git lookup in %s", elapsed)
		})
	}
}
