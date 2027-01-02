package main

import (
	"encoding/json"
	"io"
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

func TestWebImageOnlyServesLibraryPhotos(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	secret := writeFile(t, filepath.Join(t.TempDir(), "secret.jpg"), "private")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	for path, want := range map[string]int{
		a:             http.StatusOK,
		secret:        http.StatusNotFound,
		"/etc/passwd": http.StatusNotFound,
		root + "/../" + filepath.Base(filepath.Dir(secret)) + "/secret.jpg": http.StatusNotFound,
	} {
		res, err := http.Get(srv.URL + "/image?path=" + url.QueryEscape(path))
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Errorf("GET /image?path=%s: %v, want %d", path, res.Status, want)
		}
	}
}

func TestWebDeleteAllButtonKnowsWhatItWillRemove(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	writeFile(t, filepath.Join(root, "a.jpg"), "same")
	writeFile(t, filepath.Join(root, "b.jpg"), "same")
	writeFile(t, filepath.Join(root, "c.jpg"), "same")
	writeFile(t, filepath.Join(root, "d.jpg"), "other")
	writeFile(t, filepath.Join(root, "e.jpg"), "other")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	// 2 groups: 3 photos keep 1, 2 photos keep 1 -> 3 removed, into the trash bin
	for _, want := range []string{`data-remove-count="3"`, `data-has-trash="true"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("index page missing %s", want)
		}
	}
}

func TestWebDeleteAllReportsPartialFailure(t *testing.T) {
	lib, root, trash := newTestLibrary(t, contentHasher)
	writeFile(t, filepath.Join(root, "keep.jpg"), "same")
	writeFile(t, filepath.Join(root, "x", "keep.jpg"), "same")
	writeFile(t, filepath.Join(root, "y", "keep.jpg"), "same")
	writeFile(t, filepath.Join(trash, "y", "keep.jpg"), "already trashed") // clash
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/autodelete", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Removed int      `json:"removed"`
		Failed  []string `json:"failed"`
	}
	json.NewDecoder(res.Body).Decode(&body)
	if res.StatusCode != http.StatusOK || body.Removed != 1 || len(body.Failed) != 1 {
		t.Fatalf("got %v %+v, want 200 with 1 removed and 1 failure", res.Status, body)
	}
}

func TestWebShowsTooLargeCount(t *testing.T) {
	lib, root, _ := newTestLibrary(t, newFingerprinter(smallCap))
	copyFixture(t, "twin.heic", filepath.Join(root, "a.heic"))
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newMux(lib))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/status")
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil || st["tooLarge"] != 1.0 {
		t.Errorf("/status = %v (%v), want tooLarge 1", st, err)
	}
	res, err = http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, err := io.ReadAll(res.Body)
	if err != nil || !strings.Contains(string(page), "status.tooLarge") {
		t.Errorf("the page does not show the too large count: %v", err)
	}
}
