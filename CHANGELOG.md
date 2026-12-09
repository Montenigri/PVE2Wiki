# Changelog

All notable changes to this project are documented in this file.

## [1.0.0] - 2026-12-09

### Added

- First tagged release with `linux/amd64` and `linux/arm64` binaries plus `checksums.txt`.
- HTTP entrypoint and REST API used by the Vue dashboard: settings, templates, stats, connection tests and manual/forced sync.
- Environment-variable bootstrap for Proxmox, Wiki.js and dashboard settings.
- Optional HTTP Basic Auth for the dashboard.
- CI workflow that builds the Vue dashboard and runs `go vet`, `go test` and `go build`.
- Release workflow for `linux/amd64` and `linux/arm64` binaries with SHA-256 checksums.
- MIT license.
- Unit tests for entity hashing, sync diffs and the Wiki.js probe.
- Dashboard screenshot and source-build quick start in the README.

### Changed

- Module path is now `github.com/Montenigri/pve2wiki`.
- The scheduler rebuilds its clients from the current settings on each run.
- Wiki.js GraphQL errors are surfaced instead of being reported as a missing page.

### Fixed

- The repository now builds from a clean checkout (embedded UI placeholder, tracked entrypoint).
- Removed tracked runtime files (`server.log`, `server.pid`, stale engine backups).
- Renamed `wikijs schema.json` to `wikijs-schema.json`.
