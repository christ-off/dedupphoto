# Pure Go HEIC decoder, so the image stays static and `FROM scratch`

HEIC photos will be decoded with `gen2brain/heic`, which is pure Go (it runs libheif as WebAssembly). The Docker image is built with `CGO_ENABLED=0` and runs `FROM scratch`, and we want to keep that: no C libraries to update, no base image to patch, a binary that is the whole image. The choice holds only if a real HEIC photo decodes within the 512 MB container cap with one photo at a time (the scan and the watcher already share one fingerprint lock, `Library.hashMu`, and thumbnails will take the same lock). The first task of v2 is a spike that measures this on real phone photos, and this ADR is revisited if the spike fails.

The spike also has to measure how the WebAssembly runtime's memory relates to `GOMEMLIMIT=400MiB` in `example.compose.yaml`. That memory may not count against the Go limit, so a decode could stay under `GOMEMLIMIT` and still go over the 512 MB container cap. The spike reports the container's peak memory, not only Go's.

## Considered Options

- **A CGO decoder (libheif and libde265, as in `jdeng/goheif`):** rejected. It needs C libraries at build and run time, so the image would move to an Alpine or Debian base. That is bigger, has an operating system to keep patched, and breaks the static `FROM scratch` build.
- **Converting HEIC outside the app:** rejected. The photos are on a NAS and the tool is a single container. A pre-conversion step would copy every photo and double the library.

## Consequences

- A HEIC the decoder can't read will be skipped and counted as "could not be read". The file is never touched.
- The automated tests can only cover small single-image HEIC files that are generated for the purpose. Real phone files, which are tiled grids (and, on iPhone, may carry an HDR gain map), will be tested by a local test that skips itself when the sample folders are absent. The gallery's sample files are not redistributable, so they are never committed.
- The release notes will say which phones were actually tested. Android (Samsung) and the iPhone 12 Pro samples are the spike's inputs.
