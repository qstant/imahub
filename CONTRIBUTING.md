# Contributing to imahub

Thanks for your interest in improving imahub. This document explains the
branching model, commit convention and pull-request process.

## Branching model (GitHub Flow)

- `main` is the only permanent branch. It is always releasable.
- Create a short-lived branch from `main` for every change:
  - `feature/<short-name>` — new capability
  - `fix/<short-name>` — bug fix
  - `docs/<short-name>` — documentation only
  - `refactor/<short-name>` — code restructuring
- Open a Pull Request (PR) back to `main`; never push directly to `main`.
- Delete the branch after the PR is merged.

## Commit message convention

Use [Conventional Commits](https://www.conventionalcommits.org/):

    <type>(<scope>): <imperative summary>

Types: `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `ci`, `perf`, `build`.
Example: `fix(upload): handle empty directory without panic`.

## Pull request checklist

- [ ] Branch is based on the latest `main`.
- [ ] Commit messages follow the convention above.
- [ ] `bash build.sh` succeeds for both linux-amd64 and linux-arm64.
- [ ] `imahub verify` passes for rebuilt binaries.
- [ ] No secrets, tokens or private config are included.
- [ ] CHANGELOG `[Unreleased]` updated when user-visible behavior changes.

## Reporting bugs

Open an issue using the bug report template and include: your OS/architecture,
`imahub version` output, the command you ran, and what you expected vs. saw.
Please remove any personal credentials before pasting logs.

## Security issues

Do **not** open a public issue for vulnerabilities. See [SECURITY.md](SECURITY.md).
