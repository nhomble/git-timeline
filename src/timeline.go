package main

import (
	"log"
	"path"
	"time"
)

// maxCommits is how many commits each repository shows in each view.
const maxCommits = "100"

// The views that an entry can appear in.
const (
	viewLanded  = "landed"  // commits made on the branch itself, such as merges
	viewBumps   = "bumps"   // landed commits that moved a submodule
	viewCommits = "commits" // every commit, like git log
)

// Entry is a commit with when and how it reached its branch.
type Entry struct {
	Commit
	Landed time.Time `json:"landed"`
	Views  []string  `json:"views"`
	Merged []Change  `json:"merged,omitempty"`
	Bumps  []Bump    `json:"bumps,omitempty"`
}

// Bump is a submodule moving from one commit to another.
type Bump struct {
	Repo       string   `json:"repo"`
	From       string   `json:"from"` // empty if the submodule was added
	To         string   `json:"to"`
	RolledBack bool     `json:"rolledBack"`
	Changes    []Change `json:"changes"`
}

type Change struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	Message string    `json:"message"`
	Date    time.Time `json:"date"`
}

func fetchTimeline() ([]Entry, error) {
	repos, err := listRepos()
	if err != nil {
		log.Printf("Error listing repositories: %v", gitError(err))
	}
	entries := []Entry{}
	for _, repo := range repos {
		found, err := getRepoEntries(repo, repos)
		if err != nil {
			if repo.Path == "." {
				return nil, gitError(err)
			}
			log.Printf("Error getting commits for repo %s: %v", repo.Name, gitError(err))
			continue
		}
		entries = append(entries, found...)
	}
	return entries, nil
}

func getRepoEntries(repo Repo, repos []Repo) ([]Entry, error) {
	if !hasCommits(repo.Path) {
		return nil, nil
	}
	all, err := gitLog(repo.Path, "-n", maxCommits)
	if err != nil {
		return nil, err
	}
	landed, err := gitLog(repo.Path, "-n", maxCommits, "--first-parent")
	if err != nil {
		return nil, err
	}

	var entries []Entry
	index := map[string]int{}
	for _, c := range landed {
		entry := newEntry(c, repo.Name, viewLanded)
		if len(c.parents) > 1 {
			entry.Merged = getChanges(repo.Path, false, append(c.parents[1:], "--not", c.parents[0])...)
		}
		if entry.Bumps = getBumps(repo, repos, c.links); len(entry.Bumps) > 0 {
			entry.Views = append(entry.Views, viewBumps)
		}
		index[c.Hash] = len(entries)
		entries = append(entries, entry)
	}
	for _, c := range all {
		if i, ok := index[c.Hash]; ok {
			entries[i].Views = append(entries[i].Views, viewCommits)
		} else {
			entries = append(entries, newEntry(c, repo.Name, viewCommits))
		}
	}
	return entries, nil
}

func newEntry(c logCommit, repoName, view string) Entry {
	c.Repo = repoName
	return Entry{Commit: c.Commit, Landed: c.committed, Views: []string{view}}
}

func getBumps(parent Repo, repos []Repo, links []gitlink) []Bump {
	var bumps []Bump
	for _, link := range links {
		for _, repo := range repos {
			if repo.Path != path.Join(parent.Path, link.path) || link.to == "" {
				continue
			}
			bump := Bump{Repo: repo.Name, From: link.from, To: link.to}
			if link.from == "" {
				bump.Changes = getChanges(repo.Path, true, "-n", "1", link.to)
			} else {
				bump.Changes = getChanges(repo.Path, true, link.from+".."+link.to)
				if len(bump.Changes) == 0 {
					bump.Changes = getChanges(repo.Path, true, link.to+".."+link.from)
					bump.RolledBack = len(bump.Changes) > 0
				}
			}
			bumps = append(bumps, bump)
		}
	}
	return bumps
}

// getChanges lists commits in a range: either every commit by when it was
// written, or only those that landed by when they did. A submodule may not have
// fetched the range, in which case there is nothing to list.
func getChanges(repoPath string, landed bool, args ...string) []Change {
	args = append([]string{"-n", maxCommits}, args...)
	if landed {
		args = append([]string{"--first-parent"}, args...)
	}
	commits, err := gitLog(repoPath, args...)
	if err != nil {
		log.Printf("Error listing changes in %s: %v", repoPath, gitError(err))
	}
	changes := []Change{}
	for _, c := range commits {
		date := c.Date
		if landed {
			date = c.committed
		}
		changes = append(changes, Change{Hash: c.Hash, Author: c.Author, Message: c.Message, Date: date})
	}
	return changes
}
