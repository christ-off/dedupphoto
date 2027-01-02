package main

import (
	"bytes"
	"errors"
	"hash/fnv"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// The dimensions contentHasher reports for every photo.
const fakeWidth, fakeHeight = 4000, 3000

// contentHasher is a fast fake fingerprint: files with the same bytes match.
// A file whose content is "unreadable" fails, like a corrupt image would.
func contentHasher(path string) (Fingerprint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Fingerprint{}, err
	}
	if string(data) == "unreadable" {
		return Fingerprint{}, errors.New("cannot decode image")
	}
	h := fnv.New64a()
	h.Write(data)
	return Fingerprint{Hash: h.Sum64(), Details: Details{Width: fakeWidth, Height: fakeHeight}}, nil
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func newTestLibrary(t *testing.T, hasher Hasher) (*Library, string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "photos")
	trash := filepath.Join(base, "trash")
	for _, d := range []string{root, trash} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := NewLibrary(Config{Folder: root, TrashBin: trash, IsRecursive: true}, hasher)
	if err != nil {
		t.Fatal(err)
	}
	return lib, root, trash
}

func groupFiles(lib *Library) [][]string {
	var out [][]string
	for _, g := range lib.Groups() {
		out = append(out, g.Files)
	}
	return out
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// lockedBuffer collects log output written from other goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
