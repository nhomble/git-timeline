package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func messages(changes []Change) string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Message)
	}
	return strings.Join(out, ",")
}

func inView(entries []Entry, view string) []Entry {
	var out []Entry
	for _, e := range entries {
		if slices.Contains(e.Views, view) {
			out = append(out, e)
		}
	}
	return out
}

func TestMergeLandsAsOneEntry(t *testing.T) {
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-05T09:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-05T09:00:00Z")
	dir := newRepo(t, "first")
	git(t, dir, "branch", "-M", "main")
	git(t, dir, "checkout", "-q", "-b", "feature")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "two")
	git(t, dir, "checkout", "-q", "main")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-09T09:00:00Z")
	git(t, dir, "merge", "-q", "--no-ff", "-m", "merge feature", "feature")
	chdir(t, dir)

	entries, err := fetchTimeline()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(inView(entries, viewCommits)); got != 4 {
		t.Errorf("got %d commits, want 4", got)
	}
	landed := inView(entries, viewMain)
	if len(landed) != 2 || landed[0].Message != "merge feature" {
		t.Fatalf("landed = %+v, want the merge and the first commit", landed)
	}
	if got := landed[0].Landed.Day(); got != 9 {
		t.Errorf("landed on day %d, want the day of the merge", got)
	}
	if got := messages(landed[0].Merged); got != "two,one" {
		t.Errorf("merged = %q, want two,one", got)
	}
}

func TestBumpsListSubmoduleChanges(t *testing.T) {
	kid := newRepo(t, "a")
	parent := newRepo(t)
	git(t, parent, "submodule", "add", "-q", kid, "kid")
	git(t, parent, "commit", "-q", "-m", "add kid")

	checkout := filepath.Join(parent, "kid")
	git(t, checkout, "commit", "-q", "--allow-empty", "-m", "b")
	git(t, checkout, "commit", "-q", "--allow-empty", "-m", "c")
	git(t, parent, "commit", "-qam", "bump kid")
	git(t, checkout, "checkout", "-q", "HEAD~1")
	git(t, parent, "commit", "-qam", "roll back kid")

	if err := os.WriteFile(filepath.Join(parent, "readme"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, parent, "add", "readme")
	git(t, parent, "commit", "-q", "-m", "no bump")
	chdir(t, parent)

	entries, err := fetchTimeline()
	if err != nil {
		t.Fatal(err)
	}
	var bumps []Entry
	for _, entry := range entries {
		if len(entry.Bumps) > 0 {
			bumps = append(bumps, entry)
		}
	}
	if len(bumps) != 3 {
		t.Fatalf("got %d bumps, want 3: %+v", len(bumps), bumps)
	}
	for i, want := range []struct {
		message, changes string
		rolledBack       bool
	}{{"roll back kid", "c", true}, {"bump kid", "c,b", false}, {"add kid", "a", false}} {
		bump := bumps[i].Bumps[0]
		if bumps[i].Message != want.message || messages(bump.Changes) != want.changes || bump.RolledBack != want.rolledBack {
			t.Errorf("bump %d: got %q %+v, want %+v", i, bumps[i].Message, bump, want)
		}
	}
}

func TestRenamedFileListsNewName(t *testing.T) {
	dir := newRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "old"), []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "add")
	git(t, dir, "mv", "old", "new")
	git(t, dir, "commit", "-q", "-m", "rename")

	commits, err := getRepoCommits(dir, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(commits[0].Files, ","); got != "new" {
		t.Errorf("files = %q, want new", got)
	}
}
