# Security policy

## Supported versions

Only the latest release (and the `main` branch) receives security fixes.

## Reporting a vulnerability

Please do **not** open a public issue for security problems.

Report privately through GitHub Security Advisories ("Report a vulnerability" in the repository's Security tab). Include:

- A description of the issue and its impact
- Steps to reproduce (or a proof of concept)
- Affected version or commit
- Any suggested fix

You can expect an acknowledgement within a few days. Once the issue is confirmed, a fix will be prepared and a coordinated disclosure date agreed upon before details are published.

## Scope

In scope: authentication and session handling, CSRF, path traversal outside the configured root prefix, access control, S3 credential handling, XSS, and data exposure through the API or share links.

Out of scope: social engineering, denial of service through intentionally unlimited uploads (configurable via `MAX_UPLOAD_MB`), and issues caused by a bucket exposed publicly outside FLink.
