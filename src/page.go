package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"io"
	"strings"
)

var page = template.Must(template.ParseFS(webFS, "web/index.html"))

// export holds everything the page otherwise loads from the server.
type export struct {
	Repos      []Repo
	Commits    []Commit
	CSS        template.CSS
	JS         template.JS
	Favicon    template.URL
	ScriptHash string
}

// writeHTML writes the web UI as one self-contained file. Commit data is
// untrusted, so the page only allows its own script to run.
func writeHTML(w io.Writer, repos []Repo, commits []Commit) error {
	css, err := readAsset("web/styles.css")
	if err != nil {
		return err
	}
	js, err := readAsset("web/app.js")
	if err != nil {
		return err
	}
	icon, err := readAsset("web/favicon.svg")
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(js))

	var buf bytes.Buffer
	err = page.Execute(&buf, export{
		Repos:      repos,
		Commits:    commits,
		CSS:        template.CSS(css),
		JS:         template.JS(js),
		Favicon:    template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(icon))),
		ScriptHash: "sha256-" + base64.StdEncoding.EncodeToString(hash[:]),
	})
	if err != nil {
		return err
	}
	_, err = buf.WriteTo(w)
	return err
}

// readAsset normalizes line endings like browsers do, so that the script hash
// matches even if git checked the file out with CRLF.
func readAsset(name string) (string, error) {
	data, err := webFS.ReadFile(name)
	return strings.ReplaceAll(string(data), "\r\n", "\n"), err
}
