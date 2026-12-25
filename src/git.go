package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// chdirToRepoRoot moves to the top of the current repository, because git
// reports submodule paths relative to it. Outside a repository it fails.
func chdirToRepoRoot() error {
	output, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return gitError(err)
	}
	return os.Chdir(strings.TrimRight(string(output), "\r\n"))
}

// gitError replaces a bare "exit status 128" with what git printed to stderr.
func gitError(err error) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if msg := strings.TrimSpace(string(exitErr.Stderr)); msg != "" {
			return errors.New(strings.TrimPrefix(msg, "fatal: "))
		}
	}
	return err
}

func fetchCommits() ([]Commit, error) {
	var allCommits []Commit

	if isGitRepo(".") {
		parentRepoName, err := getRepoName(".")
		if err != nil {
			log.Printf("Error getting repo name: %v", err)
			cwd, err := os.Getwd()
			if err != nil {
				return nil, fmt.Errorf("failed to get current directory: %v", err)
			}
			parentRepoName = filepath.Base(cwd)
		}

		commits, err := getRepoCommits(".", parentRepoName)
		if err != nil {
			return nil, err
		}
		allCommits = append(allCommits, commits...)
	}

	repos, err := getAllRepos()
	if err != nil {
		log.Printf("Error listing submodules: %v", gitError(err))
	}
	for _, repo := range repos {
		commits, err := getRepoCommits(repo.Path, repo.Name)
		if err != nil {
			log.Printf("Error getting commits for repo %s: %v", repo.Name, err)
			continue
		}
		allCommits = append(allCommits, commits...)
	}

	return allCommits, nil
}

// listRepos returns the current repository followed by its submodules. If the
// submodules cannot be listed, it still returns the current repository.
func listRepos() ([]Repo, error) {
	var repos []Repo
	if isGitRepo(".") {
		name, err := getRepoName(".")
		if err != nil {
			return nil, err
		}
		repos = append(repos, Repo{Name: name, Path: "."})
	}
	submodules, err := getAllRepos()
	return append(repos, submodules...), err
}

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

func isGitRepo(path string) bool {
	gitDir := filepath.Join(path, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		return true
	}
	return false
}

func getRepoName(repoPath string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = repoPath
	output, err := cmd.Output()
	var repoName string
	if err == nil {
		toplevel := strings.TrimSpace(string(output))
		if toplevel != "" {
			repoName = filepath.Base(toplevel)
		}
	}

	if repoName == "" {
		if repoPath == "." {
			cwd, err := os.Getwd()
			if err != nil {
				return "", err
			}
			repoName = filepath.Base(cwd)
		} else {
			repoName = filepath.Base(repoPath)
		}
	}

	branchCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	branchCmd.Dir = repoPath
	branchOutput, err := branchCmd.Output()
	if err == nil {
		branchName := strings.TrimSpace(string(branchOutput))
		if branchName != "" {
			return fmt.Sprintf("%s (%s)", repoName, branchName), nil
		}
	}

	return repoName, nil
}

func getAllRepos() ([]Repo, error) {
	// Nested submodules are named by path, because their names are only unique
	// within their own parent.
	script := `[ "$displaypath" = "$sm_path" ] || name=$displaypath
printf "%s\0%s\n" "$name" "$displaypath"`
	cmd := exec.Command("git", "submodule", "foreach", "--quiet", "--recursive", script)
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var repos []Repo
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) >= 2 {
			submoduleName := parts[0]
			submodulePath := parts[1]

			branchCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
			branchCmd.Dir = submodulePath
			branchOutput, err := branchCmd.Output()
			if err == nil {
				branchName := strings.TrimSpace(string(branchOutput))
				if branchName != "" {
					submoduleName = fmt.Sprintf("%s (%s)", submoduleName, branchName)
				}
			}

			repos = append(repos, Repo{
				Name: submoduleName,
				Path: submodulePath,
			})
		}
	}

	return repos, nil
}

// hasCommits reports whether the current branch has any commits. A new
// repository has none, which makes git log fail.
func hasCommits(repoPath string) bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", "HEAD")
	cmd.Dir = repoPath
	return cmd.Run() == nil
}

func getRepoCommits(repoPath, repoName string) ([]Commit, error) {
	found, err := gitLog(repoPath, "-n", maxCommits)
	if err != nil {
		if !hasCommits(repoPath) {
			return nil, nil
		}
		return nil, err
	}
	var commits []Commit
	for _, c := range found {
		c.Repo = repoName
		commits = append(commits, c.Commit)
	}
	return commits, nil
}

type logCommit struct {
	Commit
	parents   []string
	committed time.Time
	links     []gitlink
}

// gitlink is a change to which commit a submodule points at.
type gitlink struct {
	path, from, to string
}

const (
	logFormat   = "--format=%H%x00%P%x00%an%x00%ae%x00%aI%x00%cI%x00%s"
	logFields   = 7
	gitlinkMode = "160000"
)

func gitLog(repoPath string, args ...string) ([]logCommit, error) {
	// A merge is compared with its first parent, to list what it brought in.
	args = append([]string{"-c", "log.showSignature=false", "log", "-z", "--raw", "--no-abbrev",
		"--diff-merges=first-parent", "--ignore-submodules=none", logFormat}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseLog(strings.Split(string(output), "\x00"))
}

// parseLog reads NUL-separated output: the fields of a commit, then for each
// file it changed ":mode mode hash hash status" and the file's path.
func parseLog(tokens []string) ([]logCommit, error) {
	var commits []logCommit
	for len(tokens) > 0 {
		token := strings.TrimPrefix(tokens[0], "\n")
		if token == "" {
			tokens = tokens[1:]
			continue
		}

		if !strings.HasPrefix(token, ":") {
			if len(tokens) < logFields {
				return nil, errors.New("unexpected output from git log")
			}
			commit := logCommit{
				Commit:  Commit{Hash: token, Author: tokens[2], Email: tokens[3], Message: tokens[6], Files: []string{}},
				parents: strings.Fields(tokens[1]),
			}
			var err error
			if commit.Date, err = time.Parse(time.RFC3339, tokens[4]); err != nil {
				return nil, err
			}
			if commit.committed, err = time.Parse(time.RFC3339, tokens[5]); err != nil {
				return nil, err
			}
			commits = append(commits, commit)
			tokens = tokens[logFields:]
			continue
		}

		change := strings.Fields(token[1:])
		paths := 1
		if len(change) == 5 && strings.ContainsAny(change[4][:1], "RC") {
			paths = 2 // a rename or copy lists the old path first
		}
		if len(change) != 5 || len(tokens) <= paths || len(commits) == 0 {
			return nil, errors.New("unexpected output from git log")
		}
		file := tokens[paths]
		tokens = tokens[paths+1:]

		commit := &commits[len(commits)-1]
		commit.Files = append(commit.Files, file)
		if change[0] == gitlinkMode || change[1] == gitlinkMode {
			link := gitlink{path: file}
			if change[0] == gitlinkMode {
				link.from = change[2]
			}
			if change[1] == gitlinkMode {
				link.to = change[3]
			}
			commit.links = append(commit.links, link)
		}
	}
	return commits, nil
}
