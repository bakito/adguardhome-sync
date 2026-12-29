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

- Go (the version in [`go.mod`](go.mod); the Makefile pins `GOTOOLCHAIN` to
  your local Go version)
- `make` and `git`
- For the end-to-end tests only: Docker, [kind](https://kind.sigs.k8s.io/),
  `kubectl` and [Helm](https://helm.sh/)

All other tools are installed on demand into `./bin` by the Makefile (see
[`.toolbox.mk`](.toolbox.mk), generated with
[bakito/toolbox](https://github.com/bakito/toolbox)). Their versions are
pinned there and kept up to date by Renovate:

| Tool | Used for |
|------|----------|
| [golangci-lint](https://golangci-lint.run/) | `make lint` |
| [mockgen](https://github.com/uber-go/mock) | `make mocks` |
| [controller-gen](https://github.com/kubernetes-sigs/controller-tools) | `make deepcopy-gen` |
| [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) | `make model` |
| [goreleaser](https://goreleaser.com/) and [syft](https://github.com/anchore/syft) | `make test-release`, releases |
| [semver](https://github.com/bakito/semver) | `make release` (maintainers) |

```bash
git clone https://github.com/bakito/adguardhome-sync.git
cd adguardhome-sync
go build ./...
```

### Useful make targets

| Target | Description |
|--------|-------------|
| `make lint` | Run golangci-lint (including the `e2e` build tag) and apply automatic fixes |
| `make test-ci` | Regenerate mocks, `go mod tidy`, run the unit tests with coverage |
| `make test` | `generate` + `lint` + `test-ci`: run this before opening a PR |
| `make generate` | Run all code generation: `model`, `mocks`, `deepcopy-gen`, `update-e2e-versions`, `docs` |
| `make model` | Download the AdGuard Home OpenAPI schema (`ADGUARD_HOME_VERSION`) and regenerate `internal/client/model` |
| `make mocks` | Regenerate the mocks in `internal/mocks` |
| `make docs` | Regenerate the generated documentation |
| `make fuzz` | Run the fuzz tests (10s each) |
| `make check-vulnerabilities` | Run govulncheck |
| `make test-release` | Build a goreleaser snapshot locally (set `GORELEASER_SKIP_SIGN=true` without cosign) |
| `make build-image` | Build the Docker image locally |
| `make e2e-setup-k8s` / `make e2e-stop-k8s` | Create / delete the kind cluster for the e2e tests |
| `make test-e2e MODE=env\|file` | Run the end-to-end tests |

`make model` and therefore `make generate`/`make test` need network access to
download the AdGuard Home OpenAPI schema.

## Making changes

1. Fork the repository and create a branch from `main`.
2. Make your change in small, focused commits, each signed off (see
   [Sign your commits](#sign-your-commits-dco)).
3. If you change generated sources (API model, mocks, deepcopy, docs, e2e
   versions), run `make generate` and commit the result. CI fails if the
   generated docs are out of date.
4. Open a pull request against `main` and describe **what** changed and
   **why**. Link related issues (e.g. `Fixes #123`).

### Commit messages

We use [Conventional Commits](https://www.conventionalcommits.org/) style
prefixes, because release notes are generated from commit messages:

- `feat: …` new functionality
- `fix: …` bug fixes
- `docs: …`, `test: …`, `chore: …` (these are left out of release notes)

Example: `fix(dhcp): apply static lease updates before adds`

### Sign your commits (DCO)

All commits must be signed off under the
[Developer Certificate of Origin 1.1](https://developercertificate.org/)
(DCO). With the sign-off you certify that you wrote the change or otherwise
have the right to submit it under the project's license.

Add the sign-off with the `-s` flag:

```bash
git commit -s -m "fix(dhcp): apply static lease updates before adds"
```

This appends a trailer to the commit message. Name and email must match the
commit author:

```
Signed-off-by: Your Name <you@example.com>
```

If you forgot the sign-off:

```bash
git commit --amend -s --no-edit   # last commit only
git rebase --signoff main         # all commits of your branch
git push --force-with-lease
```

Commits created in the GitHub web UI are signed off automatically.

## Requirements for pull requests

Every pull request must pass the CI checks run by GitHub Actions:

| Workflow | Checks | Run locally with |
|----------|--------|------------------|
| **Go** – lint | golangci-lint with [`.golangci.yaml`](.golangci.yaml) | `make lint` |
| **Go** – docs | generated docs are up to date | `make docs`, then `git diff` |
| **Go** – test | unit tests on Linux, macOS and Windows (coverage is reported to Coveralls) | `make model test-ci` |
| **Go** – test release | goreleaser snapshot build | `make test-release` |
| **e2e tests** | end-to-end tests in kind, in `env` mode (HTTPS) and `file` mode (HTTP) | see [Test policy](#test-policy) |
| **CodeQL** | static security analysis | – |
| **govulncheck** | known vulnerabilities in dependencies | `make generate check-vulnerabilities` |
| **docker-images** | the multi-arch Docker images build | `make build-image` |

In addition:

- All commits are signed off (see
  [Sign your commits](#sign-your-commits-dco)).
- Do not suppress lint findings with `//nolint` without a short
  justification comment.
- **Keep documentation in sync:** update `README.md` when you add or change
  configuration options, environment variables, flags or API behaviour.
- Pin new GitHub Actions to a full commit SHA (with the version as a
  comment), like the existing workflows.

## Test policy

- **New functionality must come with automated tests.** Bug fixes should
  include a test that fails without the fix whenever practical.
- Put unit tests next to the code they test (`*_test.go`) and use Go's
  standard `testing` package. Third-party assertion libraries (testify,
  ginkgo, gomega) are not allowed (enforced by `depguard` in the linter).
- Use the generated mocks in `internal/mocks` for the AdGuard Home client
  and the config flags; run `make mocks` after changing those interfaces.
- Changes to sync behaviour against a real AdGuard Home should, where
  feasible, be covered by the end-to-end tests in `test/e2e` (build tag
  `e2e`):

  ```bash
  make e2e-setup-k8s MODE=env   # kind cluster, image build, Helm chart
  make test-e2e MODE=env        # or MODE=file
  make e2e-stop-k8s
  ```

  See [`test/e2e/README.md`](test/e2e/README.md) for details, including
  running the sync process in your IDE (`make test-e2e-external`).
- Code that parses untrusted input (configuration, URLs, API responses) is a
  good fit for a fuzz test; see the existing `*_fuzz_test.go` files and
  `make fuzz` (add new fuzz targets to the `fuzz` target).

Maintainers may ask for additional tests before merging.

## Code style

- Code is formatted with the formatters configured in
  [`.golangci.yaml`](.golangci.yaml) (gofmt, gofumpt, goimports, gci,
  golines); `make lint` applies them automatically.
- Follow standard Go conventions ([Effective Go](https://go.dev/doc/effective_go),
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)).
- Wrap returned errors with context and avoid panics in library code.

## Releases

Releases are made by the maintainer with `make release`, which creates and
pushes a signed `vX.Y.Z` tag following
[Semantic Versioning](https://semver.org/). The release workflow then runs
`make release-ci` (goreleaser, SBOMs via syft, cosign signatures, build
provenance attestations) and builds, signs and attests the Docker images for
ghcr.io and quay.io. Contributors do not need to do anything for this.

## License

By contributing, you agree that your contributions are licensed under the
project's [LICENSE](LICENSE). The `Signed-off-by` trailer on your commits
(see [Sign your commits](#sign-your-commits-dco)) certifies that you have the
right to submit them under that license.
