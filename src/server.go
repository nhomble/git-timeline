package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	defaultPort  = 8080
	pollInterval = 2 * time.Second
)

type serverOptions struct {
	bind    string
	port    int
	portSet bool // the user chose the port, so do not fall back to another
	open    bool
}

func startServer(opts serverOptions) error {
	http.HandleFunc("/", serveIndex)
	http.HandleFunc("/api/commits", getCommits)
	http.HandleFunc("/api/events", streamEvents)
	http.HandleFunc("/web/", serveStatic)

	ln, err := listen(opts)
	if err != nil {
		return err
	}

	addr := ln.Addr().(*net.TCPAddr)
	host := addr.IP.String()
	if addr.IP.IsUnspecified() {
		host = "localhost"
	}
	url := "http://" + net.JoinHostPort(host, strconv.Itoa(addr.Port))
	fmt.Printf("git-timeline server running on %s\nPress Ctrl+C to stop\n", url)

	if opts.open {
		if err := openBrowser(url); err != nil {
			log.Printf("Failed to open browser: %v", err)
		}
	}

	return http.Serve(ln, nil)
}

// listen binds the requested port. If the default port is taken, it picks a
// free one, but a port the user asked for must be available.
func listen(opts serverOptions) (net.Listener, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(opts.bind, strconv.Itoa(opts.port)))
	if err != nil && !opts.portSet && errors.Is(err, syscall.EADDRINUSE) {
		log.Printf("Port %d is in use, picking a free one", opts.port)
		return net.Listen("tcp", net.JoinHostPort(opts.bind, "0"))
	}
	return ln, err
}

func streamEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	last := repoState()
	for {
		fmt.Fprint(w, "data: changed\n\n")
		flusher.Flush()

		state := last
		for state == last {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				state = repoState()
			}
		}
		last = state
	}
}

func repoState() string {
	var repos []Repo
	if isGitRepo(".") {
		name, _ := getRepoName(".")
		repos = append(repos, Repo{Name: name, Path: "."})
	}
	submodules, _ := getAllRepos()
	repos = append(repos, submodules...)

	var state strings.Builder
	for _, repo := range repos {
		cmd := exec.Command("git", "rev-parse", "HEAD")
		cmd.Dir = repo.Path
		head, _ := cmd.Output()
		fmt.Fprintf(&state, "%s %s\n", repo.Name, head)
	}
	return state.String()
}

func openBrowser(url string) error {
	var cmd string
	var args []string

	switch runtime.GOOS {
	case "windows":
		cmd = "cmd"
		args = []string{"/c", "start", url}
	case "darwin":
		cmd = "open"
		args = []string{url}
	default:
		cmd = "xdg-open"
		args = []string{url}
	}

	return exec.Command(cmd, args...).Start()
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html")
	w.Write(data)
}

func serveStatic(w http.ResponseWriter, r *http.Request) {
	urlPath := strings.TrimPrefix(r.URL.Path, "/web/")
	// Use path.Join (not filepath.Join) - embed.FS always uses forward slashes
	filePath := path.Join("web", urlPath)

	data, err := webFS.ReadFile(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	switch filepath.Ext(urlPath) {
	case ".css":
		w.Header().Set("Content-Type", "text/css")
	case ".js":
		w.Header().Set("Content-Type", "application/javascript")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	case ".jpg", ".jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case ".ico":
		w.Header().Set("Content-Type", "image/x-icon")
	default:
		w.Header().Set("Content-Type", "text/plain")
	}

	w.Write(data)
}

func getCommits(w http.ResponseWriter, r *http.Request) {
	commits, err := fetchCommits()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(commits)
}
