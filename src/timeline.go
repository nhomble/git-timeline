package main

import (
	"log"
	"time"
)

// The views that an entry can appear in.
const (
	viewMain    = "main"    // commits made on the branch itself, such as merges
	viewCommits = "commits" // every commit, like git log
)

// Entry is a commit with when and how it reached its branch.
type Entry struct {
	Commit
	Landed time.Time `json:"landed"`
	Views  []string  `json:"views"`
	Merged []Commit  `json:"merged,omitempty"`
}

func fetchTimeline() ([]Entry, error) {
	repos, err := listRepos()
	if err != nil {
		log.Printf("Error listing repositories: %v", gitError(err))
	}
	entries := []Entry{}
	for _, repo := range repos {
		found, err := getRepoEntries(repo)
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

func getRepoEntries(repo Repo) ([]Entry, error) {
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
		entry := newEntry(c, repo.Name, viewMain)
		if len(c.parents) > 1 {
			entry.Merged = getMerged(repo.Path, c.parents)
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

// getMerged lists the commits that a merge brought into the branch.
func getMerged(repoPath string, parents []string) []Commit {
	args := append([]string{"-n", maxCommits}, parents[1:]...)
	found, err := gitLog(repoPath, append(args, "--not", parents[0])...)
	if err != nil {
		log.Printf("Error listing merged commits in %s: %v", repoPath, gitError(err))
	}
	merged := []Commit{}
	for _, c := range found {
		merged = append(merged, c.Commit)
	}
	return merged
}
