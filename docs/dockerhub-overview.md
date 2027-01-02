# Photo Deduplicator

Find duplicate photos on your Synology NAS (or any Docker host) and remove them from a simple web page. Nothing is ever deleted automatically: you review the duplicates and choose. Removed photos go to a trash bin folder by default, so you can restore them.

Duplicates are found by their perceptual hash (pHash), which compares what photos look like. A resized or re-compressed copy can match even when the files differ.

## Features

- **Web page to review duplicates**: open each group of matching photos to see each one with its size and date, and delete the ones you don't want.
- **Delete All**: removes every duplicate in one click and keeps the largest file in each group.
- **Trash bin that keeps your folders**: `2023/Holiday/IMG_0001.jpg` goes to `<trash>/2023/Holiday/IMG_0001.jpg`. Nothing in the trash bin is ever overwritten.
- **Watches for new photos**: photos added, changed, removed or renamed in the top folder are picked up automatically.
- **Rescan button**: scans the whole library again, including subfolders, and shows its progress. The current results stay usable while it runs.
- **Low memory**: photos are processed one at a time. It runs comfortably under a 512 MB limit.
- **Synology aware**: skips `@eaDir` thumbnail folders and hidden folders.

## Quick start

On a Synology NAS, create a project in **Container Manager** with this compose file. Replace the two volume paths with your own folders:

```yaml
services:
  dedupphoto:
    image: christophec/dedupphoto:latest
    ports:
      - "8989:8888"
    restart: on-failure:5
    mem_limit: 512m
    environment:
      - GOMEMLIMIT=200MiB
    volumes:
      - /volume1/photo:/myfolder:rw
      - /volume1/docker/dedupphoto/trash:/mytrashbin:rw
```

Then open `http://<nas-ip>:8989`. The first scan takes about 300 ms per photo. You can start reviewing duplicates before it finishes.

## Volumes and port

| Path / port | Purpose |
|---|---|
| `/myfolder` | Your photo library (read-write, needed to remove photos) |
| `/mytrashbin` | Where removed photos are moved, in their original folder layout |
| `8888` | Web page (map it to any host port, e.g. `8989`) |

## Command-line options

The image runs `/dedupphoto --folder /myfolder --dryrun=false --trashbin /mytrashbin` by default. To change it, override the command:

| Option | Default | Meaning |
|---|---|---|
| `--folder` | — | Photo library to scan |
| `--trashbin` | empty | Folder for removed photos. **If empty, photos are deleted for good**, which isn't recommended |
| `--recursive` | `true` | Also scan subfolders |
| `--dryrun` | `true` | Only print the configuration and exit. Set to `false` to run |

## Supported formats

JPEG, PNG and HEIC/HEIF.

A HEIC photo too large to decode within `mem_limit` is not read, and the page counts it as "too large": over about 12 megapixels at 512 MB, 60 at 2 GB. Raise `mem_limit` to scan them.

## Tags

- `latest`: the latest stable release
- `X.Y.Z` (e.g. `1.0.0`): a specific release
- `X.Y.Z-rcN`: release candidates for testing, never tagged `latest`

Images are built for `linux/amd64` (Intel and AMD Synology models, such as the DS723+, DS920+ and DS1522+).

## Source and license

Source code, issues and changelog: https://github.com/christ-off/dedupphoto

A fork of [HappyZ/dedupphoto](https://github.com/HappyZ/dedupphoto). MIT License.
