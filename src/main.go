package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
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
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Remotes []Remote `json:"remotes"`
}

type Remote struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "server", "serve", "-s", "--serve":
			opts := parseServerFlags(os.Args[2:])
			enterRepo()
			if err := startServer(opts); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
		case "-h", "--help", "help":
			printUsage()
			os.Exit(0)
		case "version", "--version":
			fmt.Println(version())
		default:
			if strings.HasPrefix(os.Args[1], "-") {
				printTimeline(os.Args[1:])
				return
			}
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
			printUsage()
			os.Exit(1)
		}
	} else {
		printTimeline(nil)
	}
}

func printTimeline(args []string) {
	var output string
	fs := flag.NewFlagSet("git-timeline", flag.ExitOnError)
	fs.Usage = printUsage
	fs.StringVar(&output, "output", "text", "")
	fs.StringVar(&output, "o", "text", "")
	fs.Parse(args)

	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "Unexpected argument: %s\n", fs.Arg(0))
		os.Exit(1)
	}
	if output != "text" && output != "html" {
		fmt.Fprintf(os.Stderr, "Unknown output format: %s (want text or html)\n", output)
		os.Exit(1)
	}

	enterRepo()
	if output == "text" {
		commits, err := fetchCommits()
		if err != nil {
			log.Fatalf("Error fetching commits: %v", err)
		}
		printCommits(commits)
		return
	}
	entries, err := fetchTimeline()
	if err != nil {
		log.Fatalf("Error fetching commits: %v", err)
	}
	if err := writeHTML(os.Stdout, fetchRepos(), entries); err != nil {
		log.Fatalf("Error writing HTML: %v", err)
	}
}

func enterRepo() {
	if err := chdirToRepoRoot(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func parseServerFlags(args []string) serverOptions {
	var opts serverOptions
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	fs.Usage = printUsage
	fs.IntVar(&opts.port, "port", defaultPort, "")
	fs.IntVar(&opts.port, "p", defaultPort, "")
	fs.StringVar(&opts.bind, "bind", "127.0.0.1", "")
	fs.BoolVar(&opts.open, "open", false, "")
	fs.BoolVar(&opts.open, "O", false, "")
	fs.Parse(args)

	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "Unexpected argument: %s\n", fs.Arg(0))
		os.Exit(1)
	}
	if opts.port < 1 || opts.port > 65535 {
		fmt.Fprintf(os.Stderr, "Invalid port: %d\n", opts.port)
		os.Exit(1)
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" || f.Name == "p" {
			opts.portSet = true
		}
	})
	return opts
}

func printUsage() {
	fmt.Println(`git-timeline - A timeline viewer for git repositories and submodules

USAGE:
    git timeline [-o FORMAT]
    git timeline COMMAND

OPTIONS:
    --output, -o  Output format: text, or html for one self-contained file
                  (default: text)

COMMANDS:
    server      Serve the web UI and reload it when commits change
                (aliases: serve, --serve, -s)
    version     Show the version (alias: --version)
    help        Show this help message (alias: -h)

SERVER OPTIONS:
    --port, -p  Port to listen on (default: 8080, or a free port if it is taken)
    --bind      Address to listen on (default: 127.0.0.1)
    --open, -O  Open the web UI in the default browser

DEFAULT:
    When run without arguments, prints commits to stdout, newest first

EXAMPLES:
    git timeline                        # Print commits to terminal
    git timeline -o html > out.html     # Save the web UI as a file
    git timeline server                 # Serve the web UI and print its URL
    git timeline server -O              # Same, and open the browser
    git timeline server -p 3000         # Serve on port 3000
    git timeline -h                     # Show this help

DESCRIPTION:
    git-timeline helps you track changes across multiple git repositories using
    submodules. It's especially useful for GitOps and IaC workflows where you
    need to see what changed in production across many repos.

    To use with multiple repositories, create a parent repo with submodules
    pointing to the repos you want to track.`)
}

func printCommits(commits []Commit) {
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
