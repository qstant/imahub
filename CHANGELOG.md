# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.1.2] - 2026-12-05
### Added
- Anti-tamper verification (`imahub verify`) with SHA-256 + signature sidecars.
- MCP server mode (`imahub mcp serve`) exposing all capabilities as standard tools/resources.
- Daemon mode (`imahub daemon`) with adaptive throttling and heartbeat status.

### Changed
- Repository standardized: LICENSE, CHANGELOG, contributing/security/community files, SemVer tag and release.

## [2.1.1] - 2026-12-04
### Added
- Note organization: create notes into a specified notebook (`folder_id`).
- Full organization-management workflow verified in practice.

## [2.0.1] - 2026-12-04
### Fixed
- `ima tree` now shows complete `media_id` (previous 16-char tail duplicates made `qu` unusable).
- Single-file upload (`ima up`) now works (target directory did not exist before).
- All 16 simplified commands verified end-to-end.

## [2.0.0] - 2026-12-01
### Changed
- Renamed from imaup to imahub; expanded to full feature set.
