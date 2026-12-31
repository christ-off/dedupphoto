## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues on the fork `christ-off/dedupphoto` (not upstream `HappyZ/dedupphoto`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## GitHub Actions

Pin every action in `.github/workflows/` to a full commit SHA, followed by the release it matches:

```yaml
- uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
```

A tag like `@v7` can be moved to different code at any time, but a commit SHA can't. The workflow holds the Docker Hub token, so it must only run code that was reviewed.

- **Adding or updating an action:** take the latest release (`gh api repos/<owner>/<action>/releases/latest -q .tag_name`). Resolve it to its commit (`gh api repos/<owner>/<action>/commits/<tag> -q .sha`), and write both the SHA and the `# vX.Y.Z` comment. Read the release notes for breaking changes before changing the major version.
- **Keeping them current:** Dependabot (`.github/dependabot.yml`) opens a monthly pull request that bumps the SHAs and comments together. Review it and merge it once CI passes.
- The same rule applies to the Docker build image (`FROM golang:<version>@sha256:<digest>`, found with `docker buildx imagetools inspect golang:<version>`) and to `govulncheck@<version>` in CI. Dependabot also proposes updates for the Docker image and the Go modules.
- Never go back to a bare tag or branch (`@v7`, `@main`), even for a quick fix. GitHub enforces this: the repo setting "Require actions to be pinned to a full-length commit SHA" is on (Settings → Actions → General), so a workflow that uses an unpinned action fails at once.
