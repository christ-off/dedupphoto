// PROTOTYPE, throwaway: HEIC memory spike for v2 (issue #7, docs/adr/0002).
//
// Question: does gen2brain/heic (pure Go, libheif as WebAssembly) decode real
// phone HEIC photos, one at a time, inside a 512 MB container with
// GOMEMLIMIT=400MiB? The WebAssembly memory may not count against GOMEMLIMIT,
// so this reports the container's peak (cgroup memory.peak), not only Go's.
//
// Usage: heicspike [-passes N] file.heic...
// Each photo is decoded and fingerprinted (PerceptionHash, as the scan does),
// strictly one after another, then the memory figures are printed.
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/corona10/goimagehash"
	"github.com/gen2brain/heic"
	"github.com/nfnt/resize"
)

func main() {
	passes := flag.Int("passes", 1, "decode every photo this many times, to see if memory keeps growing")
	gcEach := flag.Bool("gc", false, "run runtime.GC and debug.FreeOSMemory after each photo")
	outDir := flag.String("out", "", "if set, write a 400 px JPEG of each photo here, to check the decode by eye")
	configOnly := flag.Bool("config", false, "only read each photo's dimensions (heic.DecodeConfig), to measure the cost of a size check")
	flag.Parse()
	if *configOnly {
		for _, path := range flag.Args() {
			t0 := time.Now()
			f, err := os.Open(path)
			if err != nil {
				fmt.Println(err)
				continue
			}
			cfg, err := heic.DecodeConfig(f)
			if err != nil {
				// Samsung puts the meta box after mdat, past the 256 KB the library
				// reads. Retry with only the ftyp and meta boxes, found anywhere.
				var hdr []byte
				if hdr, err = headerBoxes(f); err == nil {
					cfg, err = heic.DecodeConfig(bytes.NewReader(hdr))
				}
			}
			f.Close()
			fmt.Printf("%-34s %dx%d (%.1f MP) err=%v in %dms\n", filepath.Base(path), cfg.Width, cfg.Height, float64(cfg.Width*cfg.Height)/1e6, err, time.Since(t0).Milliseconds())
		}
		report(0, "(after size checks)", "", 0, 0)
		return
	}

	fmt.Printf("dynamic libheif: %v (an error means the WebAssembly build is used)\n", heic.Dynamic())
	fmt.Printf("GOMEMLIMIT=%s  cgroup memory.max=%s\n", os.Getenv("GOMEMLIMIT"), readFile("/sys/fs/cgroup/memory.max"))
	fmt.Printf("%-4s %-34s %-11s %8s %8s %8s | %9s %9s %9s %9s %9s\n",
		"pass", "photo", "size", "decode", "hash", "total", "cg.peak", "cg.now", "rss.peak", "go.sys", "go.heap")
	report(0, "(start)", "", 0, 0)

	for p := 1; p <= *passes; p++ {
		for _, path := range flag.Args() {
			img, dDecode, dHash, err := fingerprint(path)
			dims := ""
			if img != nil {
				dims = fmt.Sprintf("%dx%d", img.Bounds().Dx(), img.Bounds().Dy())
			}
			if err != nil {
				fmt.Printf("%-4d %-34s FAILED: %v\n", p, filepath.Base(path), err)
				continue
			}
			if *outDir != "" {
				writePreview(*outDir, path, img)
			}
			img = nil
			if *gcEach {
				runtime.GC()
				debug.FreeOSMemory()
			}
			report(p, filepath.Base(path), dims, dDecode, dHash)
		}
	}
}

func fingerprint(path string) (image.Image, time.Duration, time.Duration, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer f.Close()
	t0 := time.Now()
	img, err := heic.Decode(f)
	if err != nil {
		return nil, 0, 0, err
	}
	t1 := time.Now()
	if _, err := goimagehash.PerceptionHash(img); err != nil {
		return nil, 0, 0, err
	}
	return img, t1.Sub(t0), time.Since(t1), nil
}

func report(pass int, name string, size string, dDecode, dHash time.Duration) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Printf("%-4d %-34s %-11s %8s %8s %8s | %9s %9s %9s %9s %9s\n",
		pass, name, size, ms0(dDecode), ms0(dHash), ms0(dDecode+dHash),
		mib(readFile("/sys/fs/cgroup/memory.peak")), mib(readFile("/sys/fs/cgroup/memory.current")),
		vmHWM(), mibN(ms.Sys), mibN(ms.HeapInuse))
}

func ms0(d time.Duration) string { return fmt.Sprintf("%dms", d.Milliseconds()) }

func readFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "n/a"
	}
	return strings.TrimSpace(string(b))
}

func mib(s string) string {
	var n uint64
	if _, err := fmt.Sscan(s, &n); err != nil {
		return "n/a"
	}
	return mibN(n)
}

func mibN(n uint64) string { return fmt.Sprintf("%dMiB", n>>20) }

// vmHWM is the process's peak resident memory, Go and WebAssembly together.
func vmHWM() string {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return "n/a"
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "VmHWM:"); ok {
			var kb uint64
			fmt.Sscan(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "kB")), &kb)
			return mibN(kb << 10)
		}
	}
	return "n/a"
}

func writePreview(dir, path string, img image.Image) {
	f, err := os.Create(filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+".jpg"))
	if err != nil {
		fmt.Println("preview:", err)
		return
	}
	defer f.Close()
	jpeg.Encode(f, resize.Thumbnail(400, 400, img, resize.Bilinear), &jpeg.Options{Quality: 80})
}

// headerBoxes walks the top-level boxes and returns ftyp followed by meta,
// skipping mdat without reading it.
func headerBoxes(f *os.File) ([]byte, error) {
	var ftyp, meta []byte
	var off int64
	for ftyp == nil || meta == nil {
		var h [16]byte
		if _, err := f.ReadAt(h[:8], off); err != nil {
			return nil, errors.New("no meta box")
		}
		size := int64(binary.BigEndian.Uint32(h[:4]))
		typ := string(h[4:8])
		if size == 1 {
			if _, err := f.ReadAt(h[8:16], off+8); err != nil {
				return nil, err
			}
			size = int64(binary.BigEndian.Uint64(h[8:16]))
		}
		if size < 8 {
			return nil, errors.New("bad box")
		}
		if typ == "ftyp" || typ == "meta" {
			if size > 1<<20 {
				return nil, errors.New("box too big")
			}
			b := make([]byte, size)
			if _, err := f.ReadAt(b, off); err != nil && err != io.EOF {
				return nil, err
			}
			if typ == "ftyp" {
				ftyp = b
			} else {
				meta = b
			}
		}
		off += size
	}
	return append(ftyp, meta...), nil
}
