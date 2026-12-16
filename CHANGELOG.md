# Changelog

All notable changes to the pqindex scanner. Versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

- Builds are pinned: Go 1.27.5 (`toolchain` in go.mod, which CI and releases read) and GoReleaser 2.20.6. The scanner
  has no third-party modules, so the Go release is its only dependency; an upgrade is now a reviewed commit.

## [0.4.3] - 2026-12-16

- Paths for Pipenv and Gradle: the Pipfile now says which packages are direct (Pipfile.lock doesn't), and with
  `--resolve` each pin in Pipfile.lock or a Gradle lockfile gets its edges from its own PyPI metadata or Maven POM.
  Requirements files resolved from PyPI record their paths too.

## [0.4.2] - 2026-12-16

- Fewer false findings: crypto names in comments, in benchmarks (`benches/`), in generated bindings and tables
  (windows-sys, OID registries), in Rust constant declarations and `#[cfg(test)]` modules, and post-quantum names
  alone in a list no longer count as a package's own crypto. A package's own tests and benchmarks still count where
  they use the package itself (that is how p256 or ed25519-dalek show what they provide).
- Development dependencies: Gemfile `:development`/`:test` groups, Poetry groups other than `main`, and Composer
  `require-dev` / `packages-dev` no longer count as shipped, nor does what only they pull in.
- Go: with `--resolve`, paths for Go modules, from each module's own go.mod on proxy.golang.org.

## [0.4.1] - 2026-12-16

- Where it comes from, for more ecosystems: paths are read from Gemfile.lock (Ruby), composer.lock (PHP),
  poetry.lock (Python), packages.lock.json (.NET) and pip-compile / uv output. In a pip-compile file, only the pins
  its comments say were asked for (`-r requirements.in`) count as direct dependencies.

## [0.4.0] - 2026-12-16

- **Where it comes from.** The summary shows which of your direct dependencies bring public-key crypto in, and the
  shortest path to each package that has it (`reqwest → rustls → ring`). `pq-report.json` keeps every path, under
  `paths` on each flagged dependency. Paths come from lockfiles that record a dependency graph (Cargo.lock,
  package-lock.json, yarn, pnpm, bun, uv) and from registry resolution; go.mod, Gemfile.lock, poetry.lock and
  composer.lock don't record one yet.
- **Root causes, not chains.** A package flagged only because one of its dependencies has crypto (no algorithm of its
  own) is named under the findings table instead of as a finding of its own.
- Rust: a workspace's own crates no longer bring in their dev-dependencies through Cargo.lock.

## [0.3.1] - 2026-12-16

- Rust: `[dev-dependencies]` and `[build-dependencies]` no longer count as shipped, and a `Cargo.lock` is read as a
  dependency graph, so what only tests and builds pull in is marked dev-only. Before, a crate's test dependencies
  (reqwest under syn, for example) could make it, and everything depending on it, RSA/ECC.
- Maven: test, provided and system scope dependencies no longer count as shipped.
- A manifest that declares only dev dependencies now marks everything in its lockfile dev-only.

## [0.3.0] - 2026-12-15

- The index now lives at pqindex.autar.ai. The compare goes there (`PQINDEX_COMPARE_URL` still points it elsewhere),
  and the prompt, summary and help name it. pqindex.dev keeps answering earlier versions.

## [0.2.2] - 2026-12-15

- No changes to the scanner. This release checks the release pipeline after the move to AutarInc: the Homebrew cask
  and build provenance are written by the release job again (0.2.1's cask was written by hand and it has no
  provenance).

## [0.2.1] - 2026-12-15

- The project now lives at github.com/AutarInc/pqindex. Install with `brew install autarinc/tap/pqindex` or
  `go install github.com/AutarInc/pqindex@latest`. The old addresses redirect, and `brew upgrade pqindex` keeps
  working for an existing install. The new-release notice links to the new releases page.

## [0.2.0] - 2026-12-11

- Go TLS: a `tlsmlkem=` setting now beats a `default=` wherever each is set, as Go merges them. A module's
  `godebug tlsmlkem=1` with a main package's `//go:debug default=go1.21` was reported as classical; it keeps ML-KEM.
- Go TLS: a file under `//go:build ignore` is no longer read (the toolchain never builds it), `//go:debug` needs a
  space after it as Go requires, and two `//go:debug` values in files built under different constraints are judged as
  separate builds instead of the last one winning.
- Go TLS: GODEBUG written by the program with `os.Setenv` (a value the scan can't read, or one naming a TLS setting)
  and cipher suites taken from `tls.InsecureCipherSuites()` are listed to check by hand.
- Go TLS: GODEBUG is also read from Makefiles, Procfiles, `.envrc`, systemd units, Terraform, JSON, TOML,
  Containerfiles, zsh scripts and Go/Helm templates. Those files are read a line at a time, so a large one is read
  instead of being reported as unread.
- The registry cache (`PQINDEX_CACHE_DIR` or the platform's cache folder) is created readable by you only (0700
  folders, 0600 files). Caches written by earlier versions keep their permissions.
- `pqindex scan` takes a repo address as well as a folder: `https://github.com/owner/repo`,
  `github.com/owner/repo` or `git@host:owner/repo`. It clones the latest commit into a temporary folder with your
  own git (so private repos work wherever your git can reach them), scans it, writes the two files to the current
  folder (or `--out`) and deletes the clone. Submodules, symlinks and Git LFS files are not fetched. A private
  repo's address is still never sent to pqindex.dev.

## [0.1.0] - 2026-12-10

The first public release.

- Scans a repository's manifests, lockfiles and source code for dependencies that rely on quantum-vulnerable
  public-key crypto (RSA, elliptic curves, Diffie-Hellman).
- Fills in dependency trees for manifests without a lockfile from the public registries (npm, PyPI, Maven Central,
  nuget.org, crates.io, Packagist, pub.dev). Only packages the built-in rules list are looked up unless you add
  `--resolve`; private packages never are.
- Checks runtimes (Go, Node.js, the JDK, OpenSSL) and their TLS settings locally, including `GODEBUG`, `//go:debug`
  and TLS group lists pinned in Node, Java, OpenSSL, nginx, Apache and HAProxy configuration, and settles packages
  that follow the runtime from the runtime the repo declares.
- Writes `pq-report.json` (stays on your machine) and `pq-public.json` (public packages only, no file paths).
- Compares the public package list with pqindex.dev only when you say yes or pass `--compare`; `--no-compare` and
  `--offline` turn it off.
- Prints its results the way a repo's summary page on pqindex.dev reads: are we affected, what did we verify, what
  should we do now, and when will it be complete. One table of what ships (status, halves, next step), with what is
  only in tests or development tooling listed under it. Colour on a terminal; `NO_COLOR` turns it off.
- Binaries for macOS, Linux and Windows, with `SHA256SUMS` and build provenance, and a Homebrew cask
  (`brew install pqindex/tap/pqindex`).
