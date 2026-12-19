# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-19

### Added

- S3-compatible file browser (Cloudflare R2, MinIO, AWS S3) with folders, search, and breadcrumbs
- Streaming uploads with progress, drag and drop, and automatic multipart for large files
- Presigned downloads, inline preview (image, video, audio, PDF, text), and ZIP bulk download
- Rename, copy, move (recursive for folders), trash with restore and purge
- Public share links with expiry and revocation
- Multi-user auth with CSRF protection, rate-limited login, admin user management, and audit log
- First-run setup flow for creating the initial admin account
- React frontend with light/dark theme, table/grid views, and PWA manifest
- Single-binary deployment with embedded frontend, SQLite metadata, and Docker image
