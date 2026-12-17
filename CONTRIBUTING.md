# Contributing to This Project

Thank you for your interest in contributing! Please follow these guidelines to help us review your changes quickly and effectively.

## Table of Contents

- [Getting Started](#getting-started)
- [Development Workflow](#development-workflow)
- [Code Style](#code-style)
- [Testing](#testing)
- [Commit Messages](#commit-messages)
- [Pull Requests](#pull-requests)
- [Releasing](#releasing)
- [Reporting Issues](#reporting-issues)
- [Contact](#contact)

## Getting Started

1. **Fork the repository** and clone your fork.
2. **Install Go** (version specified in `go.mod`) and [Node.js](https://nodejs.org/) (if working with JS code).
3. Run `go mod tidy` to install Go dependencies.
4. Run `npm install` in relevant JS directories.

## Development Workflow

- Make your changes in a feature branch.
- Keep your branch up to date with the `main` branch.
- Run `make test` before submitting a pull request.

## Code Style

- **Go:** Use `gofmt` and `goimports` for formatting. Follow idiomatic Go practices.
- **JavaScript:** Use the project's `.eslintrc` or standard JS style.

## Naming Tools

- **Tools Naming Convention:** Name tools using the format `<service>-<action>`, e.g., `apps-list` or `spaces-key-create`. Use lowercase and hyphens to separate words.
- **Tools Argument Naming:** Name tool arguments using UpperCamelCase (e.g., `AppID`, `PerPage`, `Request`). This matches the convention used in Go structs and tool definitions.

## Testing

- **Go:** Run `go test ./...` to execute all tests.
- **JavaScript:** Run `npm test` in the relevant directory.
- Add or update tests for any new features or bug fixes.

## Commit Messages

- Use clear, descriptive commit messages.
- Reference issues or PRs when relevant (e.g., `Fixes #123`).

## Pull Requests

- Ensure your branch is rebased on the latest `main`.
- Provide a clear description of your changes.
- Link related issues.
- Ensure all tests pass and code is linted.

## Releasing

Releases are for maintainers with push access to `digitalocean-labs/mcp-digitalocean`. Pushing a `vX.Y.Z` tag runs the release workflow, which publishes the GitHub release, the npm package, and the Docker images, so always cut releases with the make targets below rather than tagging by hand.

`BUMP` is `major`, `minor`, or `patch`, and defaults to `patch`.

1. **Bump the version.** From an up-to-date `main` with no local changes, run:

   ```bash
   make bump_version                # e.g. 1.6.14 -> 1.6.15
   BUMP=minor make bump_version     # e.g. 1.6.14 -> 1.7.0
   ```

   This pulls `main`, updates `mcpVersion` in `cmd/mcp-digitalocean/main.go` and the version in `scripts/npm/package.json`, commits them on a `release_X.Y.Z` branch, pushes it, and opens a PR with `gh`. If `gh` is unavailable, it prints a link to open the PR in the browser. Set `PR_REMOTE=<remote>` to push the branch to a fork instead of `origin`.

2. **Merge the PR.** Include any other changes meant for the release before this point; the tag is created on whatever `main` is when you run the next step.

3. **Tag the release.** Back on `main`, with the same `BUMP` you used in step 1, run:

   ```bash
   make tag
   ```

   This pulls `main`, works out the next version from the latest tag on GitHub, asks for confirmation, and pushes an annotated `vX.Y.Z` tag on the tip of `main`.

Both targets refuse to run when the release would be inconsistent, for example when:

- you are not on `main`, have uncommitted changes, or local `main` has commits that are not on `origin/main`;
- the version in `main.go` and `package.json` does not match the tag being created, which usually means the bump PR has not merged or `BUMP` is wrong;
- `main` is already tagged, or a previous version bump was merged but never tagged.

Tags are read from GitHub, not your local clone, so stale local tags do not affect the result. If `make tag` reports that a tag already exists locally, delete it with `git tag -d vX.Y.Z` and run it again.

## Reporting Issues

- Search existing issues before opening a new one.
- Provide as much detail as possible: steps to reproduce, expected behavior, logs, etc.

## Contact

For questions, open an issue or contact the maintainers via GitHub.

---

Thank you for contributing!