# Contributing to adguardhome-sync

Thanks for your interest in improving adguardhome-sync! Bug reports, feature
ideas, documentation fixes and code are all welcome.

## Reporting bugs and requesting features

- Use [GitHub Issues](https://github.com/bakito/adguardhome-sync/issues) and
  pick the matching template (bug report, feature request, general issue).
- Include your adguardhome-sync version, AdGuard Home version(s), how you run
  it (binary, Docker, Kubernetes), and the relevant config and logs.
- **Redact credentials** (usernames, passwords, cookies, URLs with secrets)
  before posting.

**Security vulnerabilities must not be reported as public issues.** Follow
[SECURITY.md](SECURITY.md) and use GitHub private vulnerability reporting.

## Development setup

Requirements:

- Go (the version in [`go.mod`](go.mod))
- `make`
- Docker and [kind](https://kind.sigs.k8s.io/) only if you want to run the
  end-to-end tests locally

The other tools (golangci-lint, mockgen, controller-gen, goreleaser, …) are
installed into the project automatically by the Makefile.

```bash
git clone https://github.com/bakito/adguardhome-sync.git
cd adguardhome-sync
go build ./...
```

## Making changes

1. Fork the repository and create a branch from `main`.
2. Make your change in small, focused commits.
3. If you change generated sources (API model, mocks, deepcopy, docs), run
   `make generate` and commit the result. CI fails if generated docs are out
   of date.
4. Open a pull request against `main` and describe **what** changed and
   **why**. Link related issues (e.g. `Fixes #123`).

### Commit messages

We use [Conventional Commits](https://www.conventionalcommits.org/) style
prefixes, because release notes are generated from commit messages:

- `feat: …` new functionality
- `fix: …` bug fixes
- `docs: …`, `test: …`, `chore: …` (these are left out of release notes)

Example: `fix(dhcp): apply static lease updates before adds`

## Requirements for pull requests

Every pull request must:

- **Pass linting:** `make lint` (golangci-lint with the config in
  [`.golangci.yaml`](.golangci.yaml)). Do not suppress findings with
  `//nolint` without a short justification comment.
- **Pass the tests:** `make test` (runs code generation, lint, and the unit
  tests). CI also runs the unit tests on Linux, macOS and Windows, plus the
  end-to-end tests.
- **Pass the security checks run in CI** (CodeQL and govulncheck).
- **Keep documentation in sync:** update `README.md` when you add or change
  configuration options, environment variables, flags or API behaviour.

## Test policy

- **New functionality must come with automated tests.** Bug fixes should
  include a test that fails without the fix whenever practical.
- Put unit tests next to the code they test (`*_test.go`) and use Go's
  standard `testing` package. Third-party assertion libraries (testify,
  ginkgo, gomega) are not allowed (enforced by the linter).
- Use the generated mocks in `internal/mocks` for the AdGuard Home client;
  run `make mocks` after changing the client interface.
- Changes to sync behaviour against a real AdGuard Home should, where
  feasible, be covered by the end-to-end tests in `test/e2e`
  (`make e2e-setup-k8s`, then `make test-e2e MODE=env` or `MODE=file`).
- Code that parses untrusted input (configuration, URLs, API responses) is a
  good fit for a fuzz test; see the existing `*_fuzz_test.go` files and
  `make fuzz`.

Maintainers may ask for additional tests before merging.

## Code style

- Format code with `gofmt`/`goimports` (`make lint` applies fixes
  automatically).
- Follow standard Go conventions ([Effective Go](https://go.dev/doc/effective_go),
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)).
- Wrap returned errors with context and avoid panics in library code.

## Releases

Releases are made by the maintainer from signed `vX.Y.Z` tags following
[Semantic Versioning](https://semver.org/). The release workflow builds,
signs (cosign) and attests the artifacts; contributors do not need to do
anything for this.

## License

By contributing, you agree that your contributions are licensed under the
project's [LICENSE](LICENSE).
