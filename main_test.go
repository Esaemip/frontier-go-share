package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uploadRequest(t *testing.T, name, mimeType string, content []byte, token string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	h := make(textproto.MIMEHeader)
	h["Content-Disposition"] = []string{`form-data; name="file"; filename="` + name + `"`}
	h["Content-Type"] = []string{mimeType}
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	return r
}

func TestUploadAndDownload(t *testing.T) {
	dir := t.TempDir()
	s := &server{dataDir: dir, token: []byte(strings.Repeat("x", 32)), baseURL: "https://files.example.test"}
	file := []byte("hello from Go\n")
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, uploadRequest(t, "note.txt", "text/plain", file, strings.Repeat("x", 32)))
	if w.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	var result struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.URL, "https://files.example.test/files/") {
		t.Fatal(result.URL)
	}
	id := strings.TrimPrefix(result.URL, "https://files.example.test/files/")
	if !validID.MatchString(id) {
		t.Fatal(id)
	}
	stored, err := os.ReadFile(filepath.Join(dir, id))
	if err != nil || !bytes.Equal(stored, file) {
		t.Fatalf("stored: %v", err)
	}
	get := httptest.NewRecorder()
	s.routes().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/files/"+id, nil))
	if get.Code != http.StatusOK || !bytes.Equal(get.Body.Bytes(), file) {
		t.Fatalf("download: %d %q", get.Code, get.Body.String())
	}
	if !strings.Contains(get.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(get.Header())
	}
	if get.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(get.Header())
	}
}

func TestUploadRejectsBadInputs(t *testing.T) {
	s := &server{dataDir: t.TempDir(), token: []byte(strings.Repeat("x", 32)), baseURL: "http://localhost:8080"}
	cases := []struct {
		name, filename, mimeType, token string
		content                         []byte
		status                          int
	}{
		{"wrong token", "a.txt", "text/plain", "wrong", []byte("hello"), http.StatusUnauthorized},
		{"extension", "a.html", "text/html", strings.Repeat("x", 32), []byte("<h1>x</h1>"), http.StatusUnsupportedMediaType},
		{"MIME", "a.txt", "application/pdf", strings.Repeat("x", 32), []byte("hello"), http.StatusUnsupportedMediaType},
		{"content", "a.pdf", "application/pdf", strings.Repeat("x", 32), []byte("<script>alert(1)</script>"), http.StatusUnsupportedMediaType},
		{"empty", "a.txt", "text/plain", strings.Repeat("x", 32), nil, http.StatusRequestEntityTooLarge},
		{"oversize", "a.txt", "text/plain", strings.Repeat("x", 32), bytes.Repeat([]byte("a"), int(maxFileSize)+1), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.routes().ServeHTTP(w, uploadRequest(t, tc.filename, tc.mimeType, tc.content, tc.token))
			if w.Code != tc.status {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
		})
	}
	entries, err := os.ReadDir(s.dataDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unexpected stored files: %v %v", entries, err)
	}
}

func TestInvalidDownloadID(t *testing.T) {
	s := &server{dataDir: t.TempDir()}
	for _, path := range []string{"/files/not-an-id", "/files/" + strings.Repeat("f", 33)} {
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}

func TestDownloadRejectsPathTraversal(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.Mkdir(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside.json"), []byte(`{"name":"outside.txt","type":"text/plain","size":6}`), 0600); err != nil {
		t.Fatal(err)
	}

	s := &server{dataDir: dataDir}
	r := httptest.NewRequest(http.MethodGet, "/files/ignored", nil)
	r.SetPathValue("id", "../outside")
	w := httptest.NewRecorder()
	s.download(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("path traversal returned %d: %s", w.Code, w.Body.String())
	}
}
