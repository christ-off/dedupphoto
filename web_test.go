package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebDeleteAndStatus(t *testing.T) {
	lib, root, trash := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	b := writeFile(t, filepath.Join(root, "sub", "b.jpg"), "same")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("index: %v %v", err, res.Status)
	}

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/delete?path="+url.QueryEscape(b), nil)
	res, err = http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("delete: %v %v", err, res.Status)
	}
	if !exists(filepath.Join(trash, "sub", "b.jpg")) || !exists(a) {
		t.Fatal("delete did not move b.jpg to the trash bin")
	}

	req, _ = http.NewRequest(http.MethodDelete, srv.URL+"/delete?path="+url.QueryEscape("/etc/passwd"), nil)
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("deleting a file outside the library: %v", res.Status)
	}

	res, _ = http.Get(srv.URL + "/status")
	var st ScanStatus
	json.NewDecoder(res.Body).Decode(&st)
	if st.Scanning || st.Total != 2 {
		t.Fatalf("status = %+v", st)
	}
}

func TestWebDeleteReportsTrashClash(t *testing.T) {
	lib, root, trash := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	writeFile(t, filepath.Join(root, "b.jpg"), "same")
	writeFile(t, filepath.Join(trash, "a.jpg"), "older")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/delete?path="+url.QueryEscape(a), nil)
	res, _ := http.DefaultClient.Do(req)
	var body map[string]string
	json.NewDecoder(res.Body).Decode(&body)
	if res.StatusCode != http.StatusConflict || !strings.Contains(body["error"], "trash bin") {
		t.Fatalf("got %v %v", res.Status, body)
	}
}

func TestWebRescan(t *testing.T) {
	lib, _, _ := newTestLibrary(t, contentHasher)
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	res, _ := http.Get(srv.URL + "/rescan")
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /rescan: %v", res.Status)
	}
	res, _ = http.Post(srv.URL+"/rescan", "", nil)
	if res.StatusCode != http.StatusAccepted && res.StatusCode != http.StatusConflict {
		t.Fatalf("POST /rescan: %v", res.Status)
	}
	lib.WaitScan()
}
