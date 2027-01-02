package main

import (
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	lib, root, _ := newTestLibrary(t, newFingerprinter(0))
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
	lib, root, _ := newTestLibrary(t, newFingerprinter(0))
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
	lib, root, _ := newTestLibrary(t, newFingerprinter(0))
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
	lib, root, _ := newTestLibrary(t, newFingerprinter(0))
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
	lib, root, _ := newTestLibrary(t, newFingerprinter(0))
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

// A cap just over the 100 MiB kept for the app leaves room for about 30,000
// pixels, far fewer than the 640x480 of twin.heic.
const smallCap = 101 << 20

// The photo is cut in half, so decoding it would fail: counting it as "too
// large" shows it was never decoded.
func TestOverLimitHEICIsCountedTooLargeAndUntouched(t *testing.T) {
	lib, root, _ := newTestLibrary(t, newFingerprinter(smallCap))
	data := readFixture(t, "twin.heic")
	truncated := data[:len(data)/2]
	big := writeFile(t, filepath.Join(root, "a.heic"), truncated)
	copyFixture(t, "twin.jpg", filepath.Join(root, "b.jpg"))

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	if st := lib.Status(); st.TooLarge != 1 || st.Skipped != 0 || st.Done != 2 {
		t.Errorf("status = %+v, want 2 done with 1 too large", st)
	}
	if got, err := os.ReadFile(big); err != nil || string(got) != truncated {
		t.Errorf("the too large photo was touched: %v", err)
	}
}

// Samsung writes the meta box after the image data, so this also covers finding
// it there. 512 MiB is the memory cap of example.compose.yaml.
func TestMemoryCapOf512MiBReads12MPButNot50MP(t *testing.T) {
	lib, root, _ := newTestLibrary(t, newFingerprinter(512<<20))
	small := copyFixture(t, "samsung-a54-12mp.heic", filepath.Join(root, "12mp.heic"))
	copyFixture(t, "samsung-a54-50mp.heic", filepath.Join(root, "50mp.heic"))

	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	if _, ok := lib.Facts(small); !ok {
		t.Errorf("the 12 MP photo was not read")
	}
	if st := lib.Status(); st.TooLarge != 1 || st.Skipped != 0 {
		t.Errorf("status = %+v, want 1 too large", st)
	}
}

func TestHEICWithoutReadableBoxesCouldNotBeRead(t *testing.T) {
	data := readFixture(t, "twin.heic")
	for name, content := range map[string]string{
		"no meta box":     strings.Replace(data, "meta", "free", 1),
		"bad box size":    data[:8] + "\x00\x00\x00\x00",
		"cut in the meta": data[:strings.Index(data, "meta")+20],
	} {
		t.Run(name, func(t *testing.T) {
			lib, root, _ := newTestLibrary(t, newFingerprinter(smallCap))
			writeFile(t, filepath.Join(root, "a.heic"), content)

			if err := lib.Rescan(); err != nil {
				t.Fatal(err)
			}

			if st := lib.Status(); st.Skipped != 1 || st.TooLarge != 0 {
				t.Errorf("status = %+v, want 1 that could not be read", st)
			}
		})
	}
}

// The over-limit photo is logged and skipped; the watcher keeps going.
func TestWatcherSkipsTooLargeHEIC(t *testing.T) {
	var logged lockedBuffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	lib, root, _ := newTestLibrary(t, newFingerprinter(smallCap))
	if err := lib.Rescan(); err != nil {
		t.Fatal(err)
	}
	startWatcher(t, lib, 50*time.Millisecond)

	big := copyFixture(t, "twin.heic", filepath.Join(root, "big.heic"))
	eventually(t, "big.heic logged as too large", func() bool {
		return strings.Contains(logged.String(), "too large")
	})
	// A JPEG is never too large: the limit applies to HEIC and HEIF only.
	next := copyFixture(t, "twin.jpg", filepath.Join(root, "next.jpg"))

	eventually(t, "facts of next.jpg", func() bool {
		_, ok := lib.Facts(next)
		return ok
	})
	if _, ok := lib.Facts(big); ok {
		t.Errorf("the too large photo is in the library")
	}
}
