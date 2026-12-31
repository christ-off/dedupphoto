package main

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
)

//go:embed templates/*.html
var content embed.FS

var indexTemplate = template.Must(template.ParseFS(content, "templates/index.html"))

// WebImageData holds data structure for web images
type WebImageData struct {
	Mime       string `json:"mime"`
	Data       string `json:"data"`
	Size       string `json:"size"`
	CreateTime string `json:"createtime"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// server holds the web page's handlers.
type server struct {
	lib *Library
}

func newMux(lib *Library) *http.ServeMux {
	s := &server{lib: lib}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /image", s.image)
	mux.HandleFunc("DELETE /delete", s.delete)
	mux.HandleFunc("DELETE /autodelete", s.deleteAll)
	mux.HandleFunc("POST /rescan", s.rescan)
	mux.HandleFunc("GET /status", s.status)
	return mux
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	groups := s.lib.Groups()
	removeCount := 0
	for _, g := range groups {
		removeCount += len(g.Files) - 1
	}
	data := struct {
		Groups      []Group
		Status      ScanStatus
		RemoveCount int
		HasTrash    bool
	}{groups, s.lib.Status(), removeCount, s.lib.trash != ""}
	if err := indexTemplate.Execute(w, data); err != nil {
		log.Printf("error executing template: %v", err)
	}
}

func (s *server) image(w http.ResponseWriter, r *http.Request) {
	path, ok := s.lib.lookup(r.URL.Query().Get("path"))
	if !ok {
		http.Error(w, ErrNotInLibrary.Error(), http.StatusNotFound)
		return
	}
	mimeType := mime.TypeByExtension(filepath.Ext(path))
	if mimeType == "" {
		http.Error(w, "unsupported file type", http.StatusBadRequest)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to read file: %v", err), http.StatusInternalServerError)
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to get file information: %v", err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, WebImageData{
		Mime:       mimeType,
		Data:       base64.StdEncoding.EncodeToString(data),
		Size:       fmt.Sprintf("%d bytes", info.Size()),
		CreateTime: info.ModTime().Format("2006-01-02 15:04:05"),
	})
}

func (s *server) delete(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing file path"})
		return
	}
	err := s.lib.Delete(path)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]string{"message": fmt.Sprintf("image %s deleted successfully", path)})
	case errors.Is(err, ErrNotInLibrary):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrTrashOccupied), errors.Is(err, ErrLastPhoto):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		log.Printf("failed to delete image %s: %v", path, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func (s *server) deleteAll(w http.ResponseWriter, r *http.Request) {
	removed, err := s.lib.DeleteAllDuplicates()
	failed := []string{}
	if err != nil {
		log.Printf("delete all: %v", err)
		for _, e := range err.(interface{ Unwrap() []error }).Unwrap() {
			failed = append(failed, e.Error())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "failed": failed})
}

func (s *server) rescan(w http.ResponseWriter, r *http.Request) {
	if err := s.lib.StartRescan(); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, s.lib.Status())
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.lib.Status())
}

func webServer(lib *Library) error {
	log.Println("server listening on port 8888")
	return http.ListenAndServe(":8888", newMux(lib))
}
