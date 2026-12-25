package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{
		"-c", "user.name=Test",
		"-c", "user.email=test@example.com",
		"-c", "protocol.file.allow=always",
	}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func newRepo(t *testing.T, messages ...string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	for _, message := range messages {
		git(t, dir, "commit", "-q", "--allow-empty", "-m", message)
	}
	return dir
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func TestFetchCommitsFromSubdirectory(t *testing.T) {
	child := newRepo(t, "child")
	parent := newRepo(t, "parent")
	git(t, parent, "submodule", "add", "-q", child, "kid")
	sub := filepath.Join(parent, "some", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	chdir(t, sub)

	if err := chdirToRepoRoot(); err != nil {
		t.Fatal(err)
	}
	commits, err := fetchCommits()
	if err != nil {
		t.Fatal(err)
	}
	var messages []string
	for _, c := range commits {
		messages = append(messages, c.Message)
	}
	if got := strings.Join(messages, ","); got != "parent,child" {
		t.Errorf("messages = %q, want parent,child", got)
	}
}

func TestChdirToRepoRootOutsideRepository(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	t.Setenv("LC_ALL", "C")
	chdir(t, dir)

	err := chdirToRepoRoot()
	if err == nil || !strings.HasPrefix(err.Error(), "not a git repository") {
		t.Errorf("err = %v, want git's own message", err)
	}
}

func TestFetchCommitsWhenParentHasNone(t *testing.T) {
	child := newRepo(t, "child")
	parent := newRepo(t)
	git(t, parent, "submodule", "add", "-q", child, "kid")
	chdir(t, parent)

	commits, err := fetchCommits()
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Message != "child" {
		t.Errorf("got %+v, want only the child commit", commits)
	}
}

func TestGetRepoCommitsReportsBrokenHead(t *testing.T) {
	dir := newRepo(t, "first")
	head := filepath.Join(dir, ".git", "HEAD")
	if err := os.WriteFile(head, []byte("1111111111111111111111111111111111111111\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := getRepoCommits(dir, "repo"); err == nil {
		t.Error("want an error when HEAD points at a missing commit")
	}
}

func TestGetRepoCommitsWithPipes(t *testing.T) {
	dir := newRepo(t, "feat: a | b | c")
	git(t, dir, "commit", "-q", "--allow-empty", "--author=Eve | Ops <eve@example.com>", "-m", "second")

	commits, err := getRepoCommits(dir, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Fatalf("got %d commits, want 2", len(commits))
	}
	if got := commits[0].Author; got != "Eve | Ops" {
		t.Errorf("author = %q", got)
	}
	if got := commits[0].Email; got != "eve@example.com" {
		t.Errorf("email = %q", got)
	}
	if got := commits[1].Message; got != "feat: a | b | c" {
		t.Errorf("message = %q", got)
	}
}

func TestGetAllReposWithPipes(t *testing.T) {
	child := newRepo(t, "child")
	parent := newRepo(t, "parent")
	git(t, parent, "submodule", "add", "-q", child, "a|b")
	chdir(t, parent)

	repos, err := getAllRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0].Path != "a|b" {
		t.Fatalf("got %+v, want one repo at a|b", repos)
	}
}

func TestMergeCommitListsFilesItBroughtIn(t *testing.T) {
	dir := newRepo(t, "first")
	commitFile := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", name)
		git(t, dir, "commit", "-q", "-m", name)
	}
	git(t, dir, "branch", "-M", "main")
	git(t, dir, "checkout", "-q", "-b", "feature")
	commitFile("feature.txt")
	git(t, dir, "checkout", "-q", "main")
	commitFile("main.txt")
	git(t, dir, "merge", "-q", "--no-ff", "-m", "merge feature", "feature")

	commits, err := getRepoCommits(dir, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if got := commits[0].Message; got != "merge feature" {
		t.Fatalf("newest commit = %q, want the merge", got)
	}
	if got := strings.Join(commits[0].Files, ","); got != "feature.txt" {
		t.Errorf("files = %q, want feature.txt", got)
	}
}

func TestFilesKeepNamesIntact(t *testing.T) {
	dir := newRepo(t)
	want := []string{" leading space.txt", `say "hi".txt`, "日本.txt"}
	for _, name := range want {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "files")

	commits, err := getRepoCommits(dir, "repo")
	if err != nil {
		t.Fatal(err)
	}
	got := commits[0].Files
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("files = %q, want %q", got, want)
	}
}

func TestGetAllReposIncludesNestedSubmodules(t *testing.T) {
	lib := newRepo(t, "lib")
	app := newRepo(t, "app")
	git(t, app, "submodule", "add", "-q", lib, "lib")
	git(t, app, "commit", "-q", "-m", "add lib")
	parent := newRepo(t, "parent")
	git(t, parent, "submodule", "add", "-q", "--name", "named", app, "app")
	git(t, parent, "submodule", "update", "-q", "--init", "--recursive")
	chdir(t, parent)

	repos, err := getAllRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("got %+v, want 2 repos", repos)
	}
	if repos[0].Path != "app" || !strings.HasPrefix(repos[0].Name, "named (") {
		t.Errorf("submodule = %+v", repos[0])
	}
	if repos[1].Path != "app/lib" || !strings.HasPrefix(repos[1].Name, "app/lib (") {
		t.Errorf("nested submodule = %+v", repos[1])
	}
}

func TestFetchReposListsRemotesWithoutCredentials(t *testing.T) {
	kid := newRepo(t, "kid")
	dir := newRepo(t, "parent")
	git(t, dir, "submodule", "add", "-q", kid, "kid")
	git(t, dir, "remote", "add", "origin", "https://user:secret@example.com/o/r.git")
	git(t, dir, "remote", "add", "token", "https://secret@example.com/o/r.git")
	git(t, dir, "remote", "add", "ssh", "ssh://git:secret@example.com/o/r.git")
	git(t, dir, "remote", "add", "scp", "git@example.com:o/r.git")
	chdir(t, dir)

	repos := fetchRepos()
	if len(repos) != 2 {
		t.Fatalf("got %d repos, want parent and submodule: %+v", len(repos), repos)
	}
	want := map[string]string{
		"origin": "https://example.com/o/r.git",
		"token":  "https://example.com/o/r.git",
		"ssh":    "ssh://git@example.com/o/r.git",
		"scp":    "git@example.com:o/r.git",
	}
	if len(repos[0].Remotes) != len(want) {
		t.Errorf("got remotes %+v", repos[0].Remotes)
	}
	for _, remote := range repos[0].Remotes {
		if remote.URL != want[remote.Name] {
			t.Errorf("%s: got %q, want %q", remote.Name, remote.URL, want[remote.Name])
		}
	}
	if len(repos[1].Remotes) != 1 || repos[1].Remotes[0].URL != kid {
		t.Errorf("submodule remotes: got %+v, want %q", repos[1].Remotes, kid)
	}
}
