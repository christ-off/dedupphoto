## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues on the fork `christ-off/dedupphoto` (not upstream `HappyZ/dedupphoto`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Checks

Run `make check` before every commit. CI runs the same target.

## CI and releases

Before editing `.github/`, a Dockerfile `FROM` or a tool version in the `Makefile`, read `docs/agents/ci.md`.
