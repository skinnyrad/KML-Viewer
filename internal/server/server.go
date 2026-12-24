package server

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"kmlviewer/internal/kml"
)

type Server struct {
	mux    *http.ServeMux
	web    fs.FS
	mu     sync.Mutex
	doc    *kml.Document
	source string // path on disk, if any
	dialog func(defaultName string) dialogResult
}

func New(webFS fs.FS, initialFile string) (*Server, error) {
	// webFS is the embed rooted at module; we need the internal/server/web subdir
	sub, err := fs.Sub(webFS, "internal/server/web")
	if err != nil {
		return nil, err
	}
	s := &Server{
		mux:    http.NewServeMux(),
		web:    sub,
		doc:    &kml.Document{Name: "Untitled", Features: []kml.Feature{}},
		dialog: chooseSavePath,
	}
	if initialFile != "" {
		if err := s.loadFromPath(initialFile); err != nil {
			return nil, err
		}
	}
	s.routes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/document", s.handleDocument)
	s.mux.HandleFunc("/api/load", s.handleLoad)
	s.mux.HandleFunc("/api/load-path", s.handleLoadPath)
	s.mux.HandleFunc("/api/save", s.handleSave)
	s.mux.HandleFunc("/api/export", s.handleExport)
	s.mux.HandleFunc("/api/export-to-path", s.handleExportToPath)
	s.mux.HandleFunc("/api/choose-save-path", s.handleChooseSavePath)
	s.mux.HandleFunc("/api/new", s.handleNew)
	// static files
	fileServer := http.FileServer(http.FS(s.web))
	s.mux.Handle("/", fileServer)
}

func (s *Server) handleDocument(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		doc := s.doc
		source := s.source
		s.mu.Unlock()
		writeJSON(w, map[string]any{"document": doc, "source": source})
	case http.MethodPut:
		var doc kml.Document
		if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
			httpError(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		s.mu.Lock()
		s.doc = &doc
		s.mu.Unlock()
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Accept multipart upload or raw body
	var reader io.Reader
	var name string

	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			httpError(w, http.StatusBadRequest, "parse form: "+err.Error())
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			httpError(w, http.StatusBadRequest, "file field required: "+err.Error())
			return
		}
		defer f.Close()
		reader = f
		name = hdr.Filename
	} else {
		reader = r.Body
		name = r.URL.Query().Get("name")
	}
	doc, err := kml.Parse(reader)
	if err != nil {
		httpError(w, http.StatusBadRequest, "parse kml: "+err.Error())
		return
	}
	if name != "" && (doc.Name == "" || doc.Name == "Untitled") {
		doc.Name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	s.mu.Lock()
	s.doc = doc
	// don't set source for uploaded files (user must "save as" path)
	s.source = ""
	s.mu.Unlock()
	writeJSON(w, map[string]any{"document": doc, "source": ""})
}

func (s *Server) handleLoadPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if body.Path == "" {
		httpError(w, http.StatusBadRequest, "path required")
		return
	}
	if err := s.loadFromPath(body.Path); err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	doc := s.doc
	source := s.source
	s.mu.Unlock()
	writeJSON(w, map[string]any{"document": doc, "source": source})
}

func (s *Server) loadFromPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer f.Close()
	doc, err := kml.Parse(f)
	if err != nil {
		return fmt.Errorf("parse kml: %w", err)
	}
	if doc.Name == "" || doc.Name == "Untitled" {
		doc.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	s.mu.Lock()
	s.doc = doc
	abs, _ := filepath.Abs(path)
	s.source = abs
	s.mu.Unlock()
	return nil
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Path string        `json:"path"`
		Doc  *kml.Document `json:"document"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	s.mu.Lock()
	if body.Doc != nil {
		s.doc = body.Doc
	}
	doc := s.doc
	path := body.Path
	if path == "" {
		path = s.source
	}
	s.mu.Unlock()

	if path == "" {
		httpError(w, http.StatusBadRequest, "no path specified and no source file; use export or provide a path")
		return
	}
	if err := writeKMLFile(path, doc); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	abs, _ := filepath.Abs(path)
	s.mu.Lock()
	s.source = abs
	s.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "path": abs})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	// Returns the KML as a downloadable file. Accepts optional POST body with document.
	var doc *kml.Document
	if r.Method == http.MethodPost {
		var body struct {
			Document *kml.Document `json:"document"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Document != nil {
			doc = body.Document
		}
	}
	if doc == nil {
		s.mu.Lock()
		doc = s.doc
		s.mu.Unlock()
	}
	name := doc.Name
	if name == "" {
		name = "export"
	}
	name = sanitizeFilename(name) + ".kml"
	w.Header().Set("Content-Type", "application/vnd.google-earth.kml+xml")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	if err := kml.Write(w, doc); err != nil {
		// too late for status code, but log
		fmt.Println("export write error:", err)
	}
}

// handleExportToPath writes an arbitrary document (e.g. a picked-points subset) to
// disk without changing the active document or its source path.
func (s *Server) handleExportToPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Path     string        `json:"path"`
		Document *kml.Document `json:"document"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if body.Path == "" {
		httpError(w, http.StatusBadRequest, "path required")
		return
	}
	if body.Document == nil {
		httpError(w, http.StatusBadRequest, "document required")
		return
	}
	if err := writeKMLFile(body.Path, body.Document); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	abs, _ := filepath.Abs(body.Path)
	writeJSON(w, map[string]any{"ok": true, "path": abs})
}

func (s *Server) handleChooseSavePath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		DefaultName string `json:"defaultName"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	fn := s.dialog
	if fn == nil {
		fn = chooseSavePath
	}
	writeJSON(w, fn(body.DefaultName))
}

func (s *Server) handleNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	s.doc = &kml.Document{Name: "Untitled", Features: []kml.Feature{}}
	s.source = ""
	doc := s.doc
	s.mu.Unlock()
	writeJSON(w, map[string]any{"document": doc, "source": ""})
}

func writeKMLFile(path string, doc *kml.Document) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	if err := kml.Write(f, doc); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("write kml: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func httpError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "export"
	}
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == ' ' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "export"
	}
	return out
}
