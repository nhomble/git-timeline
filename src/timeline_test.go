package main

import (
	"slices"
	"strings"
	"testing"
)

func messages(commits []Commit) string {
	var out []string
	for _, c := range commits {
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
