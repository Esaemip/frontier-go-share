package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxFileSize int64 = 10 << 20
const maxRequestSize int64 = maxFileSize + (1 << 20)

var validID = regexp.MustCompile(`^[a-f0-9]{32}$`)

var allowedTypes = map[string]string{
	".txt":  "text/plain",
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
}

type metadata struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

type server struct {
	dataDir string
	token   []byte
	baseURL string
}

func main() {
	token := os.Getenv("UPLOAD_TOKEN")
	if len(token) < 32 {
		log.Fatal("UPLOAD_TOKEN must be at least 32 characters")
	}
	base := strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		log.Fatal("PUBLIC_BASE_URL must be an absolute HTTP(S) origin")
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "./data"
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		log.Fatal(err)
	}
	s := &server{dataDir: dataDir, token: []byte(token), baseURL: base}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("listening on %s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.home)
	mux.HandleFunc("GET /app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		io.WriteString(w, appJS)
	})
	mux.HandleFunc("POST /api/upload", s.upload)
	mux.HandleFunc("GET /files/{id}", s.download)
	mux.HandleFunc("HEAD /files/{id}", s.download)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return mux
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	io.WriteString(w, homeHTML)
}

func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(provided) != len(s.token) || subtle.ConstantTimeCompare([]byte(provided), s.token) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;") {
		http.Error(w, "multipart/form-data required", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestSize)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		http.Error(w, "invalid or oversized upload", http.StatusRequestEntityTooLarge)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["file"]) != 1 || len(r.MultipartForm.Value) != 0 {
		http.Error(w, "exactly one file field is required", http.StatusBadRequest)
		return
	}
	fh := r.MultipartForm.File["file"][0]
	name := fh.Filename
	if name == "" || len(name) > 120 || strings.ContainsAny(name, `/\:<>|?*`) || strings.ContainsAny(name, "\r\n\x00") || name == "." || name == ".." {
		http.Error(w, "invalid filename", http.StatusBadRequest)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	expected, ok := allowedTypes[ext]
	if !ok {
		http.Error(w, "file extension not allowed", http.StatusUnsupportedMediaType)
		return
	}
	if fh.Size == 0 || fh.Size > maxFileSize {
		http.Error(w, "file size must be 1 byte to 10 MiB", http.StatusRequestEntityTooLarge)
		return
	}
	declared, _, err := mime.ParseMediaType(fh.Header.Get("Content-Type"))
	if err != nil || declared != expected {
		http.Error(w, "declared MIME type does not match extension", http.StatusUnsupportedMediaType)
		return
	}
	in, err := fh.Open()
	if err != nil {
		http.Error(w, "cannot read upload", http.StatusBadRequest)
		return
	}
	defer in.Close()
	var head [512]byte
	n, err := io.ReadFull(in, head[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		http.Error(w, "cannot read upload", http.StatusBadRequest)
		return
	}
	detected, _, err := mime.ParseMediaType(http.DetectContentType(head[:n]))
	if err != nil || detected != expected {
		http.Error(w, "file content does not match extension", http.StatusUnsupportedMediaType)
		return
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "cannot read upload", http.StatusBadRequest)
		return
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	id := hex.EncodeToString(idBytes)
	path := filepath.Join(s.dataDir, id)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	size, copyErr := io.Copy(out, io.LimitReader(in, maxFileSize+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || size != fh.Size || size > maxFileSize {
		os.Remove(path)
		http.Error(w, "could not save file", http.StatusInternalServerError)
		return
	}
	metaPath := filepath.Join(s.dataDir, id+".json")
	metaFile, err := os.OpenFile(metaPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		os.Remove(path)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	err = json.NewEncoder(metaFile).Encode(metadata{Name: name, Type: expected, Size: size})
	closeErr = metaFile.Close()
	if err != nil || closeErr != nil {
		os.Remove(path)
		os.Remove(metaPath)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"url": s.baseURL + "/files/" + id})
}

func (s *server) download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	metaBytes, err := os.ReadFile(filepath.Join(s.dataDir, id+".json"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var meta metadata
	if json.Unmarshal(metaBytes, &meta) != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	f, err := os.Open(filepath.Join(s.dataDir, id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", meta.Type)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": meta.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", fmt.Sprint(meta.Size))
	if r.Method == http.MethodHead {
		return
	}
	io.Copy(w, f)
}
