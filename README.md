# Photo Deduplicator

[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=christ-off_dedupphoto&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=christ-off_dedupphoto)
[![Security Rating](https://sonarcloud.io/api/project_badges/measure?project=christ-off_dedupphoto&metric=security_rating)](https://sonarcloud.io/summary/new_code?id=christ-off_dedupphoto)

Photo Deduplicator is a tool designed to assist Synology NAS users in deduplicating photos, a feature not inherently provided by Synology Photo. This tool leverages the PHash algorithm for accurate deduplication while ensuring safety by not auto-deleting photos, instead offering a web server for manual deletion.

## Features

- **Deduplication**: Utilizes the PHash algorithm for accurate identification and removal of duplicate photos.
- **Safety**: Does not auto-delete photos to prevent accidental loss; provides a web server for manual deletion.
- **User-Friendly Interface**: Offers a straightforward interface for managing duplicate photos (not pretty but works).
- **Monitoring**: Watches the top of the photo folder for photos added, changed, removed or renamed. Photos added in subfolders are found by the scan at startup or by the **Rescan** button (see [docs/adr/0001](docs/adr/0001-rescan-button-instead-of-recursive-watching.md)).
- **Rescan**: The **Rescan** button scans the whole folder again and shows its progress. The previous results stay usable until the new ones are ready.

Note: The trash bin folder is provided to move the photo to the trash bin folder instead of deleting it outright. Photos keep the folder structure they had in the library (`2023/Holiday/IMG_0001.jpg` goes to `<trash bin>/2023/Holiday/IMG_0001.jpg`), so they are easy to restore. If a file with the same path is already in the trash bin, the photo is not removed and the page shows an error. The trash bin folder is never scanned. You can modify the launch command of the Docker image by removing --trashbin if you prefer immediate deletion. However, this is not recommended, and you do so at your own risk.

## Build from Source

To build the Photo Deduplicator from source, follow these steps:

```bash
docker build -t christophec/dedupphoto:latest .
```

## Usage
To use Photo Deduplicator on your Synology NAS, follow these steps:

1. Create a project using the provided `example.compose.yaml` YAML file.  
1. Start the Photo Deduplicator container.
1. Access the web server provided by Photo Deduplicator (example: `http://<nas-ip>:8989`)
1. Manually review and delete duplicate photos as needed by clicking each hash value to load and show photos.
1. (v0.2) Alternatively, you can click the "Delete All" button to remove all detected duplicates, keeping only the one with the largest file size. It asks for confirmation first, with the number of photos it will remove. A Duplicate Group always keeps at least one photo.

Note: Each image takes around 300ms to process, and the page shows an estimate of the time left. You do not have to wait for all images to go through: after a start, duplicates appear as they are found (reload the page to see new ones). During a **Rescan**, the previous results stay on the page until the new ones are ready.

The example compose file limits the container to 512 MB of memory. Photos are processed one at a time to keep memory use low.

A HEIC photo too large to decode within the container's memory limit is not read, and the page counts it as "too large". The limit follows `mem_limit`: about 12 megapixels at 512 MB and 60 megapixels at 2 GB. Raise `mem_limit` and restart to scan them. Without a memory limit, nothing is skipped as too large.

## Releases

Images are published to Docker Hub as [`christophec/dedupphoto`](https://hub.docker.com/r/christophec/dedupphoto) when a `v*` tag is pushed. A full release such as `v1.0.0` also updates `latest`. A release candidate such as `v1.0.0-rc1` is published only under its own version. Version tags are immutable on Docker Hub. Only `latest` moves.

## License
This project is licensed under [the MIT License](https://opensource.org/license/mit). See copy of the license in this git repo.