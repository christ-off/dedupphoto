package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func startWatcher(t *testing.T, lib *Library, quiet time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ready := make(chan struct{})
	go func() {
		if err := watchFolder(ctx, lib, quiet, ready); err != nil && ctx.Err() == nil {
			t.Errorf("watcher stopped: %v", err)
		}
	}()
	<-ready
}

func TestWatcherSurvivesUnreadableFileAndFindsNextPhoto(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	startWatcher(t, lib, 50*time.Millisecond)

	writeFile(t, filepath.Join(root, "broken.jpg"), "unreadable")
	time.Sleep(150 * time.Millisecond)
	b := writeFile(t, filepath.Join(root, "b.jpg"), "same")

	eventually(t, "b.jpg grouped with a.jpg", func() bool {
		g := groupFiles(lib)
		return len(g) == 1 && len(g[0]) == 2 && g[0][0] == a && g[0][1] == b
	})
}

func TestWatcherWaitsUntilFileStopsChanging(t *testing.T) {
	var mu sync.Mutex
	var hashed []string
	lib, root, _ := newTestLibrary(t, func(p string) (Fingerprint, error) {
		data, _ := os.ReadFile(p)
		mu.Lock()
		hashed = append(hashed, string(data))
		mu.Unlock()
		return contentHasher(p)
	})
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	startWatcher(t, lib, 300*time.Millisecond)

	path := filepath.Join(root, "big.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		f.WriteString("chunk")
		time.Sleep(100 * time.Millisecond)
	}
	f.Close()

	eventually(t, "file hashed", func() bool { return lib.indexed(path) })
	mu.Lock()
	defer mu.Unlock()
	if len(hashed) != 1 || hashed[0] != "chunkchunkchunkchunkchunk" {
		t.Fatalf("expected one read of the complete file, got %q", hashed)
	}
}

func TestWatcherForgetsDeletedAndRenamedPhotos(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	b := writeFile(t, filepath.Join(root, "b.jpg"), "same")
	c := writeFile(t, filepath.Join(root, "c.jpg"), "same")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	startWatcher(t, lib, 50*time.Millisecond)

	os.Remove(a)
	renamed := filepath.Join(root, "renamed.jpg")
	os.Rename(b, renamed)

	eventually(t, "group updated", func() bool {
		g := groupFiles(lib)
		return len(g) == 1 && len(g[0]) == 2 && g[0][0] == c && g[0][1] == renamed
	})
}
