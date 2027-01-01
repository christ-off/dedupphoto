# Pure Go HEIC decoder, so the image stays static and `FROM scratch`

HEIC photos are decoded with `gen2brain/heic`, built with `-tags "nodynamic wasm2go"`: libheif compiled to WebAssembly and then transpiled to Go, so no C and no WebAssembly runtime. The Docker image is built with `CGO_ENABLED=0` and runs `FROM scratch`, and we keep that: no C libraries to update, no base image to patch, a binary that is the whole image. Photos are decoded one at a time (the scan, the watcher and thumbnails share one lock, `Library.hashMu`).

A spike on real phone photos (Samsung 12.5 and 50 MP, iPhone 12 Pro grids with an HDR gain map) confirmed the choice, on three conditions. Its code and numbers are on the `prototype/heic-spike` branch (`prototype/heicspike/RESULTS.md`).

1. **`nodynamic` is required.** Without it the library's purego path, which looks for a system libheif, makes the binary dynamically linked, and it no longer starts `FROM scratch`. `wasm2go` is chosen over the default wazero runtime: it is 15–20 % faster and gives memory back better between photos.
2. **`GOMEMLIMIT` is lowered from 400MiB to 200MiB.** The decoder's memory is on the Go heap, so `GOMEMLIMIT` does govern it. At 400MiB, the container (`mem_limit: 512m`) was killed for lack of memory on the second or third photo; at 200MiB it peaked at 427 MiB over 27 decodes.
3. **A photo too big for the container's memory is skipped before decoding.** Decoding needs about 34 bytes per pixel at peak: 430 MiB for 12.5 MP, 1.68 GiB for 50 MP. The app reads its own memory cap (cgroup `memory.max`) and skips a HEIC with more than about (cap − 100 MB) ÷ 34 bytes of pixels: about 12 MP at 512m, 55 MP at 2g. Its dimensions are read from the file's `meta` box first, which costs under 1 ms. Samsung writes that box after the image data, past the 256 KB that `heic.DecodeConfig` reads, so the app finds the `ftyp` and `meta` boxes itself and passes only those.

## Considered Options

- **A CGO decoder (libheif and libde265, as in `jdeng/goheif`):** rejected. It needs C libraries at build and run time, so the image would move to an Alpine or Debian base. That is bigger, has an operating system to keep patched, and breaks the static `FROM scratch` build.
- **Converting HEIC outside the app:** rejected. The photos are on a NAS and the tool is a single container. A pre-conversion step would copy every photo and double the library.
- **A fixed pixel limit as a setting, or a default `mem_limit` of 2g:** rejected. A setting has to be kept in step with `mem_limit` by hand, and 2 GB is a lot to ask of a NAS for the occasional 50 MP photo. With the limit worked out from the cap, raising `mem_limit` is all it takes.

## Consequences

- A HEIC the decoder can't read is skipped and counted as "could not be read". A HEIC over the pixel limit is skipped and counted separately as "too large", and the page shows that count, so the user knows to raise `mem_limit`. Neither file is ever touched.
- Decoding takes 0.6–0.9 s for a 12 MP photo and 2.4 s for 50 MP, so a library with many HEIC photos takes hours to fingerprint on a first scan.
- libheif applies the HEIF rotation itself, so a decoded HEIC is already upright and must not be rotated again by its EXIF Orientation.
- The automated tests use small single-image HEIC files generated for the purpose, and the owner's own phone photos, committed as `test_images/samsung-a54-12mp.heic` and `test_images/samsung-a54-50mp.heic` with fake GPS coordinates. A photo is only committed if it is the owner's own and its location is fake. The iPhone gallery files in `temp_heic/` are not redistributable, so they are never committed: a local test covers them and skips itself when the folder is absent.
- The release notes will say which phones were actually tested: Samsung (12.5 and 50 MP) and iPhone 12 Pro.
