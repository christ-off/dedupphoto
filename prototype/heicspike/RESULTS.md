# PROTOTYPE, throwaway: HEIC memory spike results (issue #7, ADR 0002)

**Question:** does `gen2brain/heic` v0.7.2 (pure Go, libheif as WebAssembly) decode real phone
HEIC photos one at a time inside `mem_limit: 512m`, and does its memory count against `GOMEMLIMIT`?

**Inputs:** 1 Samsung photo (3060×4080, `sample_heic/`) and 8 iPhone 12 Pro gallery photos
(4032×3024 grids, `temp_heic/`). Not committed: not redistributable, personal metadata.

**Setup:** `CGO_ENABLED=0`, `FROM scratch`, `docker run --memory=512m`, 4 arm64 cores.
Each photo is decoded, then fingerprinted with `PerceptionHash`, as the scan does. Peak is the
cgroup's `memory.peak`, so it covers Go and WebAssembly together.

## Verdict: it fits, with three conditions

1. **Build with `-tags nodynamic`.** Without that tag the library's purego path (which looks for a
   system libheif) makes the binary dynamically linked, and it fails to start `FROM scratch`
   (`exec /heicspike: no such file or directory`).
2. **The WebAssembly memory is on the Go heap**, so `GOMEMLIMIT` does govern it. That's the
   opposite of what ADR 0002 feared. But **`GOMEMLIMIT=400MiB` is too high**: both builds were
   OOM-killed (exit 137) on the 2nd or 3rd photo, because the GC let one decode's memory linger
   while the next decode grew. `GOMEMLIMIT=200MiB` kept the peak at 427–428 MiB over 27 decodes.
   A `runtime.GC()` after each photo also worked (427–474 MiB).
3. **The headroom is about 80 MiB.** One 12 MP decode needs about 430 MiB at its peak (the input,
   libheif's planes, the NRGBA output inside WebAssembly, and the NRGBA copy in Go). A 50 MP
   HEIC needs about 1.68 GiB and does not fit (see below).

## Numbers

| Build | `GOMEMLIMIT=400MiB` | `400MiB` + GC after each | `200MiB` | Decode time | Uncapped peak (1 photo) |
|---|---|---|---|---|---|
| wazero (default) | **OOM-killed** | 474 MiB, OK | 428 MiB, OK | 0.64–1.05 s | 424–616 MiB |
| `wasm2go` tag | **OOM-killed** | 427 MiB, OK | 427 MiB, OK | 0.56–0.87 s | 409–604 MiB |

- `wasm2go` (decoder transpiled to Go, no wazero) is 15–20 % faster and settles lower between
  photos (200 MiB vs 200–264 MiB at `200MiB`; 8 MiB vs 160–220 MiB after a forced GC).
- The perceptual hash takes about 11 ms; the decode is all the cost. At about 0.7 s per photo,
  10,000 HEIC photos take about 2 h to fingerprint on this machine. A NAS will be slower.
- Binary size: 7.5 MB with wazero, 7.3 MB with wasm2go, before the app's templates.
- The uncapped peaks are higher only because, without a limit, the GC lets the heap double.

## 50 MP photo (Samsung, 6120×8160, 4.8 MB), added after the first round

| Cap (`GOMEMLIMIT=200MiB`, `wasm2go`) | Result |
|---|---|
| 512m, 1g, 1536m | **OOM-killed** |
| 1792m, 2g | OK, peak **1678–1682 MiB**, 2 passes |

- Decoding takes 2.4 s with wasm2go and 3.0 s with wazero. The picture is correct (checked by eye).
- **Memory grows with the pixel count:** about 34 bytes per pixel at peak (430 MiB at 12.5 MP,
  1680 MiB at 50 MP). So 512 MB holds photos up to about 13 MP, and a 50 MP photo needs a 2 GB cap.
- **A size check before decoding is possible and cheap**, so oversized photos can be skipped
  without risking the container. `heic.DecodeConfig` reads only the first 256 KB, and
  **Samsung writes the `meta` box after `mdat`, at the end of the file**, so it fails on both
  Samsung files ("decode failed"). Passing it only the `ftyp` and `meta` boxes, found by walking
  the top-level boxes (`headerBoxes` in `main.go`, about 40 lines, mdat never read), gives the
  right dimensions for all 10 files in under 1 ms, at 11 MiB.

## Also learned

- The grids are stitched into the full image, colours are right, and the iPhone HDR gain map is
  simply ignored: the base image decodes. Checked by eye on 400 px previews.
- The photos came out **upright**: libheif applies the HEIF rotation (`irot`) itself. The `/thumb`
  endpoint must not rotate a HEIC again by its EXIF Orientation; confirm this with a rotated
  fixture when building it.

## Run it

```sh
docker build -t heicspike --build-arg TAGS="nodynamic wasm2go" prototype/heicspike
docker run --rm --memory=512m -e GOMEMLIMIT=200MiB -v "$PWD/temp_heic:/a:ro" heicspike -passes 3 $(cd temp_heic && printf "/a/%s " *.heic)
```

Flags: `-passes N` repeats the set, `-gc` forces a GC after each photo, `-out DIR` writes previews,
`-config` only reads each photo's dimensions (with the Samsung fallback).
