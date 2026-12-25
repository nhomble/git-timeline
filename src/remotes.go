package main

import (
	"log"
	"os/exec"
	"regexp"
	"strings"
)

func fetchRepos() []Repo {
	repos, err := listRepos()
	if err != nil {
		log.Printf("Error listing repositories: %v", gitError(err))
	}
	for i := range repos {
		repos[i].Remotes, err = getRemotes(repos[i].Path)
		if err != nil {
			log.Printf("Error listing remotes for repo %s: %v", repos[i].Name, gitError(err))
		}
	}
	return repos
}

func getRemotes(repoPath string) ([]Remote, error) {
	cmd := exec.Command("git", "remote", "-v")
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var remotes []Remote
	for _, line := range strings.Split(string(output), "\n") {
		name, rest, _ := strings.Cut(line, "\t")
		if i := strings.LastIndex(rest, " (fetch)"); i >= 0 {
			remotes = append(remotes, Remote{Name: name, URL: stripCredentials(rest[:i])})
		}
	}
	return remotes, nil
}

var (
	httpUserInfo = regexp.MustCompile(`^(?i)(https?://)[^/]*@`)
	urlPassword  = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*://[^/:@]*):[^/]*@`)
)

// stripCredentials removes tokens and passwords, because the page can be shared.
func stripCredentials(url string) string {
	url = httpUserInfo.ReplaceAllString(url, "$1")
	return urlPassword.ReplaceAllString(url, "$1@")
}
