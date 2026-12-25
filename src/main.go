package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"
)

//go:embed web/*
var webFS embed.FS

type Commit struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	Email   string    `json:"email"`
	Date    time.Time `json:"date"`
	Message string    `json:"message"`
	Files   []string  `json:"files"`
	Repo    string    `json:"repo"`
}

type Repo struct {
	Name string
	Path string
}

func main() {
	port := 8080 // Default port

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-s", "--serve":
			// Check for --port flag
			if len(os.Args) > 2 && (os.Args[2] == "--port" || os.Args[2] == "-p") {
				if len(os.Args) > 3 {
					if p, err := strconv.Atoi(os.Args[3]); err == nil && p > 0 && p < 65536 {
						port = p
					} else {
						fmt.Fprintf(os.Stderr, "Invalid port: %s\n", os.Args[3])
						os.Exit(1)
					}
				} else {
					fmt.Fprintf(os.Stderr, "--port requires a value\n")
					os.Exit(1)
				}
			}
			enterRepo()
			startServer(port)
		case "-h", "--help", "help":
			printUsage()
			os.Exit(0)
		default:
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
			printUsage()
			os.Exit(1)
		}
	} else {
		// Default mode: print commits to stdout
		enterRepo()
		printCommits()
	}
}

// enterRepo moves to the repository root, or exits if there is no repository.
func enterRepo() {
	if err := chdirToRepoRoot(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`git-timeline - A timeline viewer for git repositories and submodules

USAGE:
    git-timeline [COMMAND]

COMMANDS:
    serve       Start the web UI server (opens browser on http://localhost:8080)
    help        Show this help message

OPTIONS:
    --port, -p  Specify port for web server (default: 8080)

DEFAULT:
    When run without arguments, prints commits to stdout in chronological order

EXAMPLES:
    git-timeline                        # Print commits to terminal
    git-timeline --serve                # Start web UI on port 8080
    git-timeline --serve --port 3000    # Start web UI on port 3000
    git-timeline --serve -p 9090        # Start web UI on port 9090
    git-timeline --help                 # Show this help

DESCRIPTION:
    git-timeline helps you track changes across multiple git repositories using
    submodules. It's especially useful for GitOps and IaC workflows where you
    need to see what changed in production across many repos.

    To use with multiple repositories, create a parent repo with submodules
    pointing to the repos you want to track.`)
}

func printCommits() {
	commits, err := fetchCommits()
	if err != nil {
		log.Fatalf("Error fetching commits: %v", err)
	}

	for i := 0; i < len(commits); i++ {
		for j := i + 1; j < len(commits); j++ {
			if commits[i].Date.Before(commits[j].Date) {
				commits[i], commits[j] = commits[j], commits[i]
			}
		}
	}

	for _, commit := range commits {
		fmt.Printf("%s | %s | %s | %s | %s\n",
			commit.Date.Format("2006-01-02 15:04:05"),
			commit.Repo,
			commit.Author,
			commit.Hash[:8],
			commit.Message,
		)
	}
}
