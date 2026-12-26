package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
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
	repos, err := listRepos()
	if err != nil {
		log.Printf("Error listing repositories: %v", gitError(err))
	}
	var allCommits []Commit
	for _, repo := range repos {
		commits, err := getRepoCommits(repo.Path, repo.Name)
		if err != nil {
			if repo.Path == "." {
				return nil, err
			}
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

// maxCommits is how many commits to show for each repository.
const maxCommits = "100"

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
}

const (
	logFormat = "--format=%H%x00%P%x00%an%x00%ae%x00%aI%x00%cI%x00%s"
	logFields = 7
)

func gitLog(repoPath string, args ...string) ([]logCommit, error) {
	// A merge is compared with its first parent, to list what it brought in.
	args = append([]string{"-c", "log.showSignature=false", "log", "-z", "--raw", "--no-abbrev",
		"--diff-merges=first-parent", logFormat}, args...)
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
		last := &commits[len(commits)-1]
		last.Files = append(last.Files, tokens[paths])
		tokens = tokens[paths+1:]
	}
	return commits, nil
}
