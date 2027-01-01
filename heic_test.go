package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func readFixture(t *testing.T, fixture string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("test_images", fixture))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// copyFixture copies a committed fixture into the test library.
func copyFixture(t *testing.T, fixture, dest string) string {
	t.Helper()
	return writeFile(t, dest, readFixture(t, fixture))
}

func TestScanGroupsHEICWithItsJPEGTwin(t *testing.T) {
	lib, root, _ := newTestLibrary(t, readFingerprint)
	heicPhoto := copyFixture(t, "twin.heic", filepath.Join(root, "a.HEIC"))
	jpegPhoto := copyFixture(t, "twin.jpg", filepath.Join(root, "b.jpg"))

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	want := [][]string{{heicPhoto, jpegPhoto}}
	if got := groupFiles(lib); !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %v, want %v (status %+v)", got, want, lib.Status())
	}
}

func TestScanReadsAPhonePhoto(t *testing.T) {
	lib, root, _ := newTestLibrary(t, readFingerprint)
	p := copyFixture(t, "samsung-a54-12mp.heic", filepath.Join(root, "phone.heic"))

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	got, ok := lib.Facts(p)
	if !ok {
		t.Fatalf("phone photo not read: %+v", lib.Status())
	}
	// Stored 4080x3060 with a 90° rotation, so upright it is portrait.
	if got.Width != 3060 || got.Height != 4080 {
		t.Errorf("got %dx%d, want 3060x4080", got.Width, got.Height)
	}
}

// A .heif file may declare the generic HEIF brand "mif1" as its major brand.
func TestScanReadsGenericHEIFBrand(t *testing.T) {
	lib, root, _ := newTestLibrary(t, readFingerprint)
	p := copyFixture(t, "twin.heic", filepath.Join(root, "a.heif"))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	copy(data[8:12], "mif1") // the major brand of the ftyp box
	writeFile(t, p, string(data))

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	if _, ok := lib.Facts(p); !ok {
		t.Fatalf("photo not read: %+v", lib.Status())
	}
}

func TestCorruptHEICIsSkippedAndUntouched(t *testing.T) {
	lib, root, _ := newTestLibrary(t, readFingerprint)
	data := readFixture(t, "twin.heic")
	truncated := data[:len(data)/2]
	bad := writeFile(t, filepath.Join(root, "a.heic"), truncated)
	copyFixture(t, "twin.jpg", filepath.Join(root, "b.jpg"))

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	if st := lib.Status(); st.Skipped != 1 || st.Done != 2 {
		t.Errorf("status = %+v, want 2 done with 1 skipped", st)
	}
	if got, err := os.ReadFile(bad); err != nil || string(got) != truncated {
		t.Errorf("the unreadable photo was touched: %v", err)
	}
}

func TestWatcherReadsHEIC(t *testing.T) {
	lib, root, _ := newTestLibrary(t, readFingerprint)
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	startWatcher(t, lib, 50*time.Millisecond)

	p := copyFixture(t, "twin.heic", filepath.Join(root, "new.heic"))

	eventually(t, "facts of new.heic", func() bool {
		_, ok := lib.Facts(p)
		return ok
	})
}

func TestScanListsOnlySupportedPhotos(t *testing.T) {
	lib, root, _ := newTestLibrary(t, contentHasher)
	for _, name := range []string{"a.jpg", "b.JPEG", "c.png", "d.heic", "e.HeIf", "f.gif", "g.bmp"} {
		writeFile(t, filepath.Join(root, name), name)
	}

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]bool{"a.jpg": true, "b.JPEG": true, "c.png": true, "d.heic": true, "e.HeIf": true, "f.gif": false, "g.bmp": false} {
		if _, got := lib.Facts(filepath.Join(root, name)); got != want {
			t.Errorf("%s listed: %v, want %v", name, got, want)
		}
	}
}
