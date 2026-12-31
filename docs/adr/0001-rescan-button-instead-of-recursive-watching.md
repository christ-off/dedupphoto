# Rescan button instead of watching subfolders

Only the top library folder is watched for new photos. Photos added in subfolders are picked up by a scan at startup or by the **Rescan** button in the web page. Watching every subfolder would need one Linux watch per folder (`fs.inotify.max_user_watches`, as low as 8192 on some NAS systems), and big photo libraries sorted by date have more folders than that. We can't ask users to raise that limit on their NAS.

## Considered Options

- **Watch every subfolder:** this hits the watch limit on large libraries. It would then either fail at startup or go partly blind without telling anyone.
- **Re-scan on a timer:** rejected for now. A rescan in v1 re-fingerprints the whole library, so the button lets the user choose when to pay that cost.

## Consequences

During a rescan, the previous results stay usable, so the page can still delete photos. Deletes made while the rescan runs are applied to the new results before they replace the old ones.
