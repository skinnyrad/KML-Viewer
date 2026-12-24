package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kmlviewer/internal/kml"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	s := &Server{
		mux: http.NewServeMux(),
		web: os.DirFS("web"),
		doc: &kml.Document{Name: "Untitled", Features: []kml.Feature{}},
	}
	s.routes()
	return s
}

func TestDocumentSaveLoadPathAndExport(t *testing.T) {
	s := newTestServer(t)
	tmp := t.TempDir()
	path := filepath.Join(tmp, "sample.kml")
	if err := os.WriteFile(path, []byte(`<kml><Document><name>Demo</name><Placemark><name>A</name><Point><coordinates>1,2</coordinates></Point></Placemark></Document></kml>`), 0o644); err != nil {
		t.Fatal(err)
	}

	// load-path
	body, _ := json.Marshal(map[string]string{"path": path})
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/load-path", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("load-path code=%d body=%s", rec.Code, rec.Body.String())
	}
	var loaded struct {
		Document kml.Document `json:"document"`
		Source   string       `json:"source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if len(loaded.Document.Features) != 1 || loaded.Source != path {
		t.Fatalf("bad load result: %+v", loaded)
	}

	// add a feature and save to a new path
	loaded.Document.Features = append(loaded.Document.Features, kml.Feature{
		ID: "n2", Name: "Added", Lat: 5, Lon: 6, Style: kml.Style{Icon: "star", Color: "#ff0000", Scale: 1},
	})
	outPath := filepath.Join(tmp, "sub", "edited.kml")
	saveBody, _ := json.Marshal(map[string]any{"path": outPath, "document": loaded.Document})
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/save", bytes.NewReader(saveBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save code=%d body=%s", rec.Code, rec.Body.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !strings.Contains(string(data), "<name>Added</name>") || !strings.Contains(string(data), "6.00000000,5.00000000,0") {
		t.Fatalf("unexpected saved kml:\n%s", data)
	}

	// export
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(`{"document":{"name":"X","features":[]}}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("export code=%d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "kml") {
		t.Fatalf("content-type = %q", rec.Header().Get("Content-Type"))
	}
	_, _ = io.Copy(io.Discard, rec.Body)

	// export-to-path writes a subset without changing the active document or source
	subsetPath := filepath.Join(tmp, "subset.kml")
	subset := kml.Document{
		Name: "Picked",
		Features: []kml.Feature{
			{ID: "p1", Name: "Picked One", Lat: 5, Lon: 6, Style: kml.Style{Icon: "flag", Color: "#ff0000", Scale: 1}},
		},
	}
	subsetBody, _ := json.Marshal(map[string]any{"path": subsetPath, "document": subset})
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/export-to-path", bytes.NewReader(subsetBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("export-to-path code=%d body=%s", rec.Code, rec.Body.String())
	}
	data, err = os.ReadFile(subsetPath)
	if err != nil {
		t.Fatalf("read subset: %v", err)
	}
	if !strings.Contains(string(data), "<name>Picked One</name>") || strings.Contains(string(data), "<name>Added</name>") {
		t.Fatalf("unexpected subset kml:\n%s", data)
	}
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/document", nil))
	var after struct {
		Document kml.Document `json:"document"`
		Source   string       `json:"source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if after.Source != outPath || len(after.Document.Features) != 2 || after.Document.Name != "Demo" {
		t.Fatalf("active document was changed: %+v", after)
	}
}
