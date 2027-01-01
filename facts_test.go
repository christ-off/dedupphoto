package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanStoresPhotoFacts(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "12345")
	modified := time.Date(2020, 5, 17, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(a, modified, modified); err != nil {
		t.Fatal(err)
	}

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	got, ok := lib.Facts(a)
	if !ok {
		t.Fatal("no facts for a scanned photo")
	}
	if got.Size != 5 || !got.ModTime.Equal(modified) {
		t.Errorf("size %d, modified %v; want 5, %v", got.Size, got.ModTime, modified)
	}
	if got.Width != fakeWidth || got.Height != fakeHeight || !got.CaptureDate.IsZero() {
		t.Errorf("got %dx%d taken %v, want %dx%d and no Capture Date", got.Width, got.Height, got.CaptureDate, fakeWidth, fakeHeight)
	}
}

func TestWatcherStoresPhotoFacts(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	startWatcher(t, lib, 50*time.Millisecond)

	a := writeFile(t, filepath.Join(root, "a.jpg"), "12345")

	eventually(t, "facts of a.jpg", func() bool {
		got, ok := lib.Facts(a)
		return ok && got.Size == 5 && got.Width == fakeWidth && got.Height == fakeHeight && !got.ModTime.IsZero()
	})
}

func TestPhotoChangedDuringRescanKeepsItsNewFacts(t *testing.T) {
	bh := &blockingHasher{pauseOn: "z.jpg", reached: make(chan struct{}), resume: make(chan struct{})}
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "old")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "z.jpg"), "zzz")
	lib.hash = bh.hash
	if err := lib.StartRescan(); err != nil {
		t.Fatal(err)
	}
	<-bh.reached // a.jpg is already in the new results

	writeFile(t, a, "longer than before")
	// AddFile waits for the scan's fingerprint lock, so it runs alongside.
	added := make(chan error, 1)
	go func() { added <- lib.AddFile(a) }()
	close(bh.resume)
	if err := <-added; err != nil {
		t.Fatal(err)
	}
	lib.WaitScan()

	if got, _ := lib.Facts(a); got.Size != 18 {
		t.Errorf("size %d, want 18", got.Size)
	}
}

func TestFingerprintReadsDimensions(t *testing.T) {
	got, err := calculateHash("test_images/test_ori.png")
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 800 || got.Height != 640 || !got.CaptureDate.IsZero() {
		t.Errorf("got %dx%d taken %v, want 800x640 and no Capture Date", got.Width, got.Height, got.CaptureDate)
	}
}
