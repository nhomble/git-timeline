package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteHTML(t *testing.T) {
	want := `</script><script>alert("x")</script> <!-- 日本`
	var buf bytes.Buffer
	if err := writeHTML(&buf, []Repo{{Name: want}}, []Entry{{Commit: Commit{Hash: "abc", Message: want, Files: []string{}}}}); err != nil {
		t.Fatal(err)
	}
	html := buf.String()

	if strings.Contains(html, "<script>alert") {
		t.Error("commit message was not escaped")
	}
	if strings.Contains(html, `"/web/`) {
		t.Error("exported page still loads files from the server")
	}

	_, data, _ := strings.Cut(html, `<script type="application/json" id="commits">`)
	data, _, _ = strings.Cut(data, "</script>")
	var got []Commit
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatalf("embedded commits are not valid JSON: %v\n%s", err, data)
	}
	if len(got) != 1 || got[0].Message != want {
		t.Errorf("got %+v, want message %q", got, want)
	}
}

func TestServedPageLoadsFromServer(t *testing.T) {
	w := httptest.NewRecorder()
	serveIndex(w, httptest.NewRequest("GET", "/", nil))

	html := w.Body.String()
	if !strings.Contains(html, `src="/web/app.js"`) || strings.Contains(html, `id="commits"`) {
		t.Errorf("unexpected page:\n%s", html)
	}
}
