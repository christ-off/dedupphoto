# CI and supply chain

## Pin everything by digest

Pin every action in `.github/workflows/` to a full commit SHA, followed by the release it matches:

```yaml
- uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
```

A tag like `@v7` can be moved to different code at any time, but a commit SHA can't. The workflow holds the Docker Hub token, so it must only run code that was reviewed. GitHub enforces this for actions: the repo setting "Require actions to be pinned to a full-length commit SHA" is on, so a workflow with an unpinned action fails at once.

The same rule applies to:
- the Docker build image: `FROM golang:<version>@sha256:<digest>`, found with `docker buildx imagetools inspect golang:<version>`
- the check tools in the `Makefile`: `<module>@<version>`

## Updating a pin

- **Actions:** take the latest release (`gh api repos/<owner>/<action>/releases/latest -q .tag_name`), resolve it to its commit (`gh api repos/<owner>/<action>/commits/<tag> -q .sha`), and write both the SHA and the `# vX.Y.Z` comment. Read the release notes before changing the major version.
- **Dependabot** (`.github/dependabot.yml`) opens weekly pull requests for actions, the Docker build image and Go modules. Merge them once CI passes.

## Releases

A `v*` tag publishes `christophec/dedupphoto` to Docker Hub. On Docker Hub, version tags are immutable and only `latest` moves.
