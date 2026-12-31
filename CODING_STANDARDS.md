# Coding standards

Read during review. `make check` enforces formatting, vet, staticcheck, complexity (cognitive complexity of 15 or less) and known vulnerabilities, so these rules cover only what a tool can't check. Terms are defined in `GLOSSARY.md`.

## Photo safety

This tool removes real photos from people's libraries. Every change that touches a file applies all of these rules:

- **A Duplicate Group always keeps one photo.** Any code path that removes photos, singly, in bulk or concurrently, leaves at least one existing photo in its group. Removals go through `Library.Delete`, which serialises them and checks the rest of the group.
- **The Trash Bin is append-only.** A move into the Trash Bin keeps the photo's path relative to the library and refuses when that path is taken. Nothing in the Trash Bin is ever overwritten or removed by the tool.
- **File access uses scanned paths.** A path from a request is a lookup key only. Read, move or remove the path that `Library.lookup` returns, which is one the scan found inside the library.
- **Bulk removal asks first.** Any action that removes more than one photo from one click shows the count, and whether the photos go to the Trash Bin or are deleted for good, before it runs.
- **Failures are reported, never hidden.** A file that can't be read, moved or removed is logged and reported to the page, and the work continues with the next photo.

## Tests

- A safety rule gets a test that fails when the rule's code is removed. Break the code on purpose once to see it fail.
- Tests that need a scan in a given state use the `blockingHasher` and the `contentHasher` (`library_test.go`, `testhelpers_test.go`) rather than real images or sleeps.
