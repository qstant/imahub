# Security Policy

## Supported versions

| Version | Supported |
| ------- | --------- |
| 2.1.x   | yes       |
| 2.0.x   | security fixes only |
| < 2.0   | no        |

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's
"Report a vulnerability" (Security Advisory) on this repository.
Include: affected version, reproduction steps, impact, and a suggested fix if
you have one. You will receive an acknowledgement and a status update.

Please do not disclose the issue publicly until a fix is released.

## Credentials and secrets

- `kb_id` / `client_id` / `api_key` are personal credentials. Never commit a
  filled `config.json`; use `config.example.json` and environment variables.
- `config.json` and any private key files are excluded via `.gitignore`.
- The tool runs a built-in secret scan before upload (`imahub scan`) and refuses
  files that look like they contain credentials.

## Anti-tamper verification

Released binaries ship with `*.sig.json` sidecars. Verify with
`imahub verify` and check the published SHA-256 before running a downloaded
binary. Set `IMAHUB_GUARD=strict` to make tampered binaries refuse to run.
