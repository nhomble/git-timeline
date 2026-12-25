package main

import "testing"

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
