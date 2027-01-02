package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestScanGroupsDuplicates(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	b := writeFile(t, filepath.Join(root, "2023", "b.jpg"), "same")
	writeFile(t, filepath.Join(root, "c.jpg"), "different")
	writeFile(t, filepath.Join(root, "notes.txt"), "same")

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	want := [][]string{{b, a}}
	if got := groupFiles(lib); !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	st := lib.Status()
	if st.Scanning || st.Done != 3 || st.Total != 3 {
		t.Fatalf("status = %+v", st)
	}
}

func TestScanSkipsTrashSynologyAndHiddenFolders(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "photos")
	trash := filepath.Join(root, "trash") // trash bin inside the library
	writeFile(t, filepath.Join(root, "a.jpg"), "same")
	writeFile(t, filepath.Join(trash, "a.jpg"), "same")
	writeFile(t, filepath.Join(root, "@eaDir", "a.jpg"), "same")
	writeFile(t, filepath.Join(root, ".hidden", "a.jpg"), "same")

	lib, err := NewLibrary(Config{Folder: root, TrashBin: trash, IsRecursive: true}, contentHasher)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("expected no duplicate groups, got %v", got)
	}
}

func TestScanNonRecursive(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "photos")
	writeFile(t, filepath.Join(root, "a.jpg"), "same")
	writeFile(t, filepath.Join(root, "sub", "b.jpg"), "same")
	lib, err := NewLibrary(Config{Folder: root, IsRecursive: false}, contentHasher)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("expected no groups, got %v", got)
	}
}

func TestUnreadableImagesAreSkipped(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	writeFile(t, filepath.Join(root, "bad.jpg"), "unreadable")
	writeFile(t, filepath.Join(root, "ok.jpg"), "fine")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	if st := lib.Status(); st.Skipped != 1 || st.Done != 2 {
		t.Fatalf("status = %+v", st)
	}
}

func TestNewLibraryRejectsTrashBinEqualToLibrary(t *testing.T) {
	root := t.TempDir()
	_, err := NewLibrary(Config{Folder: root, TrashBin: root + string(filepath.Separator)}, contentHasher)
	if err == nil {
		t.Fatal("expected an error when the trash bin is the library folder")
	}
}

// blockingHasher pauses on a chosen file so a test can act during a rescan.
type blockingHasher struct {
	pauseOn string
	reached chan struct{}
	resume  chan struct{}
	once    sync.Once
}

func (b *blockingHasher) hash(path string) (Fingerprint, error) {
	if filepath.Base(path) == b.pauseOn {
		b.once.Do(func() {
			close(b.reached)
			<-b.resume
		})
	}
	return contentHasher(path)
}

func TestOldResultsStayUsableDuringRescan(t *testing.T) {
	bh := &blockingHasher{pauseOn: "z.jpg", reached: make(chan struct{}), resume: make(chan struct{})}
	lib, root, trash := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	b := writeFile(t, filepath.Join(root, "b.jpg"), "same")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	lib.hash = bh.hash
	writeFile(t, filepath.Join(root, "z.jpg"), "zzz")
	if err := lib.StartRescan(); err != nil {
		t.Fatal(err)
	}
	<-bh.reached // a.jpg and b.jpg are already in the new results

	if !lib.Status().Scanning {
		t.Fatal("expected a scan in progress")
	}
	if err := lib.StartRescan(); !errors.Is(err, ErrScanInProgress) {
		t.Fatalf("second rescan: err = %v, want ErrScanInProgress", err)
	}
	if got := groupFiles(lib); !reflect.DeepEqual(got, [][]string{{a, b}}) {
		t.Fatalf("old results not usable during rescan: %v", got)
	}
	if err := lib.Delete(b); err != nil {
		t.Fatal(err)
	}

	close(bh.resume)
	lib.WaitScan()

	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("photo deleted during the rescan came back: %v", got)
	}
	if !exists(filepath.Join(trash, "b.jpg")) {
		t.Fatal("b.jpg not in trash bin")
	}
}

func TestDeleteOnlyIndexedPhotos(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	other := writeFile(t, filepath.Join(t.TempDir(), "x.jpg"), "x")
	writeFile(t, filepath.Join(root, "a.jpg"), "a")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(other); !errors.Is(err, ErrNotInLibrary) {
		t.Fatalf("err = %v, want ErrNotInLibrary", err)
	}
	if !exists(other) {
		t.Fatal("file outside the library was removed")
	}
}

func TestDeleteMissingFileIsForgotten(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	writeFile(t, filepath.Join(root, "b.jpg"), "same")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	os.Remove(a)
	if err := lib.Delete(a); err == nil {
		t.Fatal("expected an error deleting a missing file")
	}
	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("missing file still listed: %v", got)
	}
}

func TestDeleteAllKeepsLargestExistingPhoto(t *testing.T) {
	sizeHasher := func(path string) (Fingerprint, error) { return Fingerprint{Hash: 1}, nil } // everything matches
	lib, root, trash := newTestLibrary(t, sizeHasher)
	small := writeFile(t, filepath.Join(root, "small.jpg"), "s")
	big := writeFile(t, filepath.Join(root, "big.jpg"), "bigger content")
	gone := writeFile(t, filepath.Join(root, "gone.jpg"), "the biggest content of all")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	os.Remove(gone) // removed outside the tool, not noticed

	if _, err := lib.DeleteAllDuplicates(); err != nil {
		t.Fatal(err)
	}
	if !exists(big) {
		t.Fatal("keeper was removed")
	}
	if exists(small) || !exists(filepath.Join(trash, "small.jpg")) {
		t.Fatal("small.jpg should be in the trash bin")
	}
	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("groups after delete all: %v", got)
	}
}

func TestDeleteAllSkipsGroupWithOnlyOneExistingPhoto(t *testing.T) {
	lib, root, _ := newTestLibrary(t, func(string) (Fingerprint, error) { return Fingerprint{Hash: 1}, nil })
	a := writeFile(t, filepath.Join(root, "a.jpg"), "a")
	b := writeFile(t, filepath.Join(root, "b.jpg"), "bb")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	os.Remove(b)
	if _, err := lib.DeleteAllDuplicates(); err != nil {
		t.Fatal(err)
	}
	if !exists(a) {
		t.Fatal("the only remaining photo was removed")
	}
}

func TestAddFileReplacesChangedPhoto(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "one")
	b := writeFile(t, filepath.Join(root, "b.jpg"), "two")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, b, "one")
	if err := lib.AddFile(b); err != nil {
		t.Fatal(err)
	}
	if got := groupFiles(lib); !reflect.DeepEqual(got, [][]string{{a, b}}) {
		t.Fatalf("groups = %v", got)
	}
	writeFile(t, b, "three")
	if err := lib.AddFile(b); err != nil {
		t.Fatal(err)
	}
	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("stale group after change: %v", got)
	}
}

func TestPerceptualHashMatchesResizedCopy(t *testing.T) {
	ori, err := newFingerprinter(0)("test_images/test_ori.png")
	if err != nil {
		t.Fatal(err)
	}
	same, err := newFingerprinter(0)("test_images/test_resize_same_format.png")
	if err != nil {
		t.Fatal(err)
	}
	other, err := newFingerprinter(0)("test_images/test_another.png")
	if err != nil {
		t.Fatal(err)
	}
	if ori.Hash != same.Hash {
		t.Errorf("resized copy should match: %d vs %d", ori.Hash, same.Hash)
	}
	if ori.Hash == other.Hash {
		t.Error("different photo should not match")
	}
}

func TestFirstScanShowsDuplicatesWhileRunning(t *testing.T) {
	bh := &blockingHasher{pauseOn: "z.jpg", reached: make(chan struct{}), resume: make(chan struct{})}
	lib, root, _ := newTestLibrary(t, bh.hash)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	b := writeFile(t, filepath.Join(root, "b.jpg"), "same")
	writeFile(t, filepath.Join(root, "z.jpg"), "zzz")

	if err := lib.StartRescan(); err != nil {
		t.Fatal(err)
	}
	<-bh.reached // a.jpg and b.jpg are fingerprinted, z.jpg is not

	if got := groupFiles(lib); !reflect.DeepEqual(got, [][]string{{a, b}}) {
		t.Fatalf("first scan should show duplicates as it finds them, got %v", got)
	}
	if st := lib.Status(); st.DuplicateGroups != 1 {
		t.Fatalf("status should count 1 duplicate group, got %+v", st)
	}
	if err := lib.Delete(b); err != nil {
		t.Fatal(err)
	}
	close(bh.resume)
	lib.WaitScan()

	if got := lib.Groups(); len(got) != 0 {
		t.Fatalf("photo deleted during the first scan came back: %v", got)
	}
	if st := lib.Status(); st.Generation != 1 || st.Scanning {
		t.Fatalf("status = %+v", st)
	}
}

func TestStatusEstimatesTimeLeft(t *testing.T) {
	bh := &blockingHasher{pauseOn: "c.jpg", reached: make(chan struct{}), resume: make(chan struct{})}
	lib, root, _ := newTestLibrary(t, bh.hash)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	var clock atomic.Value
	clock.Store(t0)
	lib.now = func() time.Time { return clock.Load().(time.Time) }
	for _, n := range []string{"a.jpg", "b.jpg", "c.jpg", "d.jpg"} {
		writeFile(t, filepath.Join(root, n), n)
	}

	if err := lib.StartRescan(); err != nil {
		t.Fatal(err)
	}
	<-bh.reached // a.jpg and b.jpg done, 2 photos left
	clock.Store(t0.Add(10 * time.Second))

	st := lib.Status()
	if st.Done != 2 || st.Total != 4 || st.SecondsLeft != 10 {
		t.Fatalf("status = %+v, want 2/4 done and 10 seconds left", st)
	}
	close(bh.resume)
	lib.WaitScan()
	if st := lib.Status(); st.SecondsLeft != 0 {
		t.Fatalf("no time left once done, got %+v", st)
	}
}

func TestDeleteRefusesLastPhotoOfGroup(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
	b := writeFile(t, filepath.Join(root, "b.jpg"), "same")
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(a); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(b); !errors.Is(err, ErrLastPhoto) {
		t.Fatalf("err = %v, want ErrLastPhoto", err)
	}
	if !exists(b) {
		t.Fatal("the last photo of the group was removed")
	}
}

func TestConcurrentDeletesKeepOnePhoto(t *testing.T) {
	for i := 0; i < 20; i++ {
		lib, root, _ := newTestLibrary(t, contentHasher)
		a := writeFile(t, filepath.Join(root, "a.jpg"), "same")
		b := writeFile(t, filepath.Join(root, "b.jpg"), "same")
		if err := lib.Rescan(); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for _, p := range []string{a, b} {
			wg.Add(1)
			go func(p string) { defer wg.Done(); lib.Delete(p) }(p)
		}
		wg.Wait()
		if !exists(a) && !exists(b) {
			t.Fatal("two deletes at once removed every photo of the group")
		}
	}
}
