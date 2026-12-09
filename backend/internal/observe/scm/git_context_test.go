package scm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestDiscoverSubjects_CancelsGitLookup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake git uses a POSIX shell")
	}
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	script := "#!/bin/sh\n: > \"$SCM_TEST_GIT_STARTED\"\nexec sleep 3\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SCM_TEST_GIT_STARTED", started)

	store := &fakeStore{
		sessions: []domain.SessionRecord{{ID: "p-1", ProjectID: "p", Metadata: domain.SessionMetadata{Branch: "feat"}}},
		projects: map[string]domain.ProjectRecord{"p": {ID: "p", Path: t.TempDir()}},
	}
	obs := newTestObserver(store, &fakeProvider{}, &fakeLifecycle{}, time.Unix(0, 0).UTC())
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	subjects, repos, err := obs.discoverSubjects(ctx)
	elapsed := time.Since(start)
	if _, err := os.Stat(started); err != nil {
		t.Fatalf("git lookup was not started: %v", err)
	}
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("context error = %v, want deadline exceeded", ctx.Err())
	}
	if elapsed > 2*time.Second {
		t.Fatalf("git lookup ignored observer cancellation: discovery took %s", elapsed)
	}
	if err != nil || len(subjects) != 0 || len(repos) != 0 {
		t.Fatalf("failed origin lookup should be skipped, got %d subjects, %d repos, error %v", len(subjects), len(repos), err)
	}
	if store.projects["p"].RepoOriginURL != "" {
		t.Fatal("failed origin lookup persisted a remote URL")
	}
	t.Logf("cancelled blocked git lookup in %s", elapsed)
}
