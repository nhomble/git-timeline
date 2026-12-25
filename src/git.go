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

func getRepoCommits(repoPath, repoName string) ([]Commit, error) {
	// Separate fields with NUL, which cannot appear in names or messages
	cmd := exec.Command("git", "log", "--pretty=format:%H%x00%an%x00%ae%x00%ad%x00%s", "--date=iso", "-n", "100")
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		if !hasCommits(repoPath) {
			return nil, nil
		}
		return nil, err
	}

	var commits []Commit
	lines := strings.Split(string(output), "\n")

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		parts := strings.Split(line, "\x00")
		if len(parts) < 5 {
			continue
		}

		date, err := time.Parse("2006-01-02 15:04:05 -0700", parts[3])
		if err != nil {
			log.Printf("Error parsing date %s: %v", parts[3], err)
			continue
		}

		files, err := getCommitFiles(repoPath, parts[0])
		if err != nil {
			log.Printf("Error getting files for commit %s: %v", parts[0], err)
			files = []string{}
		}
		if files == nil {
			files = []string{}
		}

		commit := Commit{
			Hash:    parts[0],
			Author:  parts[1],
			Email:   parts[2],
			Date:    date,
			Message: parts[4],
			Files:   files,
			Repo:    repoName,
		}

		commits = append(commits, commit)
	}

	return commits, nil
}

func getCommitFiles(repoPath, hash string) ([]string, error) {
	cmd := exec.Command("git", "show", "-z", "--first-parent", "-m", "--name-only", "--pretty=format:", hash)
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var files []string
	for _, file := range strings.Split(string(output), "\x00") {
		if file != "" {
			files = append(files, file)
		}
	}

	return files, nil
}
