# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](http://keepachangelog.com/en/1.0.0/)
and this project adheres to [Semantic Versioning](http://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.14.1] - 2026-12-01

### Security
- Upgraded Go to 1.27.4.
- Upgraded Go dependencies, including `conjur-api-go` to v0.23.0.

## [0.14.0] - 2026-10-08

### Security
- Zero secret byte buffers through a shared `memzero.Clear` helper that keeps the
  buffer live with `runtime.KeepAlive`, so the compiler cannot drop the clear as
  a dead store.
- Upgraded Go to 1.27.3.
- Update Go to 1.27.2 and golang.org/x/net to v0.61.0 (GO-2026-6603, 6605, 6607,
  6608, 6610, 6611, 6612, 6613, 6617)
- Suppress core dumps on macOS, BSD and Solaris as well as Linux: summon sets
  `RLIMIT_CORE` to 0 at startup on every run. The subprocess inherits the hard
  limit and cannot raise it, so programs run under summon no longer produce core
  dumps on these platforms.

### Added
- SPIFFE Workload API authentication: summon's built-in Conjur provider now
  supports zero-static-credential authentication using SPIFFE/SPIRE platform
  identity. Both X.509-SVID (authn-cert with a SPIRE-issued certificate) and
  JWT-SVID (authn-jwt with a SPIRE-issued token) paths are supported via a
  thin routing guard in the built-in provider that delegates all auth-type
  selection to `conjur-api-go`. Set `SPIFFE_ENDPOINT_SOCKET` to the SPIRE
  agent socket and configure the matching Conjur authenticator; `conjur-api-go`
  routes the auth call automatically. (CNJR-14843)
- Add daemon mode (`--refresh`, aliases `--daemon` and `--sidecar`): keep
  running, periodically re-fetch secrets, rewrite changed secret files
  atomically and gracefully restart the subprocess when secrets rotate.
  Configurable via `SUMMON_REFRESH_*` and `SUMMON_RESTART_ON_ROTATION`; see the
  README "Refresh mode" section. Not supported on Solaris (`--refresh` exits
  with an error there). (CNJR-15643)

### Fixed
- Bound the wait for `CONJUR_AUTHN_TOKEN_FILE` at startup. Previously summon
  (built-in Conjur provider) hung forever when the file did not exist. It now
  waits up to 30s (configurable via `SUMMON_AUTHN_TOKEN_FILE_WAIT`, `0` to not
  wait) and then exits with a configuration error; a directory or unreadable
  file fails immediately.
- Fail when finalizing a push-to-file secret file fails. Previously an error from
  the final atomic rename was ignored, so Summon carried on and the secret file
  was left missing or stale; it now reports "failed to finalize push to file"
  and returns an error.
- An empty `SUMMON_PROVIDER` (or none set) with no provider directory installed now
  falls back to the built-in Conjur provider instead of failing with "No provider
  directory found". (CNJR-15385)
- `SPIFFE_ENDPOINT_SOCKET=""` with JWT-SVID authentication configured now reports an
  error naming `SPIFFE_ENDPOINT_SOCKET` instead of "Must specify a JWT token". (CNJR-15385)
- A bare absolute `SPIFFE_ENDPOINT_SOCKET` path (no scheme) is normalized to
  `unix://<path>`; a relative path is rejected with a configuration error. (CNJR-15385)
- Fix interactive child commands stopping (state T, SIGTTIN) when summon is run
  in a terminal; the regression was introduced in 0.13.0 by the Setpgid change
  (commit 5af7e13) that placed the child in a background process group without
  granting it foreground terminal access (CNJR-15475,
  [#266](https://github.com/cyberark/summon/issues/266))

## [0.13.1] - 2026-08-21

### Security
- Update Go to 1.26.7

## [0.13.0] - 2026-07-13

### Security
- Scrub `JWT_TOKEN_PATH` and `CONJURRC` from child process environments to prevent credential path leakage to the child program (CNJR-14597)

### Added
- Suppress Linux core dumps at startup via `Setrlimit(RLIMIT_CORE)` (CNJR-13728)
- External provider binaries time out via `SUMMON_PROVIDER_TIMEOUT` (Go duration,
  default 60s) on both one-shot and stream invocation paths (CNJR-13727)
- Built-in Conjur provider validates authn-cert client certificate file paths at startup and surfaces configuration errors before authentication (CNJR-14097)
- Filter non-executable files from the default provider directory so summon ignores scripts or data files that are not runnable providers (CNJR-14597)
- Add `SUMMON_PROVIDER_VERSION_TIMEOUT` (Go duration, default 5s) to cap each provider binary invoked during `--all-provider-versions`; slow binaries no longer block the version listing indefinitely (CNJR-14597)
- Validate `CONJUR_NETRC_PATH` is a regular file before loading Conjur config; surfaces a clear configuration error if the path is a directory or does not exist (CNJR-14597)
- Document `CONJUR_SSL_CERTIFICATE` vs `CONJUR_CERT_FILE` precedence (inline PEM wins) in README (CNJR-14597)

### Changed
- Stream/interactive mode prefers `SUMMON_PROVIDER_TIMEOUT`; `CONJUR_HTTP_TIMEOUT`
  (integer seconds) remains a deprecated stream-only fallback for provider binary
  deadlines and is unchanged as the built-in Conjur HTTP timeout (CNJR-13727)
- Built-in Conjur provider defaults to read-only credential storage mode so new invocations do not write to shared keychain or netrc; set `CONJUR_CREDENTIAL_STORAGE_MODE=readwrite` to restore write caching (CNJR-13619)
- Provider timeout (`SUMMON_PROVIDER_TIMEOUT`) now bounds wall-clock time even when the provider forks grandchild processes; uses process-group signals and `WaitDelay` so the pipe is force-closed if a grandchild outlives the deadline (CNJR-14597)
- Signals to the child program are now delivered to its entire process group so grandchildren do not outlive the child (CNJR-14597)

### Fixed
- Fix `format: properties` to emit Java-compatible unquoted values instead of Go `%q` quoting
  ([cyberark/summon#264](https://github.com/cyberark/summon/issues/264), CNJR-14251)
- Fix built-in Conjur provider dispatch so fetch matches `Path()` (`conjur (built-in)`) and uses the short-circuit path (CNJR-13496)
- Unset `CONJUR_*` credentials in Summon's process space before exec (CNJR-13496)
- Skip provider invocation when all secrets.yml entries are literals; previously summon would start the provider binary with no secrets to fetch, hanging indefinitely on providers that wait for stdin input (CNJR-14597)
- Emit `slog.Warn` when a double-quoted YAML literal contains an embedded newline from a `\n` escape (CNJR-14597)
- Return "authentication failed: authenticator not found" instead of "variable not found" when a 404 comes from an auth endpoint (e.g. JWT webservice not configured in Conjur policy) (CNJR-14597)
- Apply `DefaultValue` for literal specs with an empty path so `!str:default='fallback'` entries inject the fallback value instead of an empty string (CNJR-14597)

## [0.12.0] - 2026-04-14

### Added
- Add built-in Conjur provider; summon no longer requires a separate `summon-conjur` binary (CNJR-13594)

## [0.11.1] - 2026-04-14

### Fixed
- Fix regression to continue to support empty environment sections in `secrets.yml` (CNJR-13617)

## [0.11.0] - 2026-03-12

### Added
- Add support for writing secrets to files (CNJR-12226)
- Add support for writing secrets to files using custom templates (CNJR-12228)
- Update Go to 1.26

## [0.10.10] - 2025-12-10

### Fixed
- Fix handling of multi-line environment parameters
  ([cyberark/summon#260](https://github.com/cyberark/summon/issues/260), CNJR-11775)

## [0.10.9] - 2025-11-21

### Added
- Add support for CONJUR_HTTP_TIMEOUT environment variable to configure provider timeout, and default to 60s (CNJR-10839)

## [0.10.8] - 2025-11-10

### Changed
- Update Go to 1.25 (CONJSE-2067)

## [0.10.7] - 2025-10-27

### Changed
- Updated Go dependencies

## [0.10.6] - 2025-09-15

### Changed
- Updated documentation to align with Conjur Enterprise name change to Secrets Manager. (CNJR-10976)

## [0.10.5] - 2025-06-30

### Fixed
- Fix inconsistent behavior when fetching large numbers of variables
  ([cyberark/summon#258](https://github.com/cyberark/summon/issues/258), CNJR-10325)

## [0.10.4] - 2025-04-01

### Changed
- Upgrade Go to 1.24 and bump dependencies

## [0.10.3] - 2025-02-07

### Fixed
- Fix unhelpful error message when specifying nonexistent environment
  [cyberark/summon#63](https://github.com/cyberark/summon-conjur/issues/63)

## [0.10.2] - 2025-01-10

### Changed
- Fix: bring back the --up flag [#254](https://github.com/cyberark/summon/issues/254), [#255](https://github.com/cyberark/summon/pull/255).

## [0.10.1] - 2024-08-14

### Changed
- Fixed a bug that caused Summon to not properly handle a situation where a secret
  to be fetched did not exist (CNJR-6093)

## [0.10.0] - 2024-07-29

### Added
- Introduced secrets streaming from providers (CNJR-3580)
- Upgrade Go to 1.22.4
- Added NOTICES.txt file to project

## [0.9.8] - 2024-04-25

### Security
- Upgrade golang.org/x/net to v0.24.0 (CONJSE-1862)

## [0.9.7] - 2024-03-21

### Security
- Upgrade Go to 1.22 (CONJSE-1842)

## [0.9.6] - 2023-06-14

### Security
- Upgrade golang.org/x/net to v0.10.0, golang.org/x/crypto to v0.9.0,
  golang.org/x/sys to v0.8.0, and Go to 1.20
  [cyberark/summon#247](https://github.com/cyberark/summon/pull/247)
- Upgrade golang.org/x/net to v0.7.0 for CVE-2022-41721 and CVE-2022-41722 (not vulnerable)
  [cyberark/summon#245](https://github.com/cyberark/summon/pull/245)

## [0.9.5] - 2022-09-28
### Changed
- Upgraded example Dockerfile to use python:3.11
  [cyberark/summon#243](https://github.com/cyberark/summon/pull/243)
- Upgrade Go to 1.19
  [cyberark/summon#240](https://github.com/cyberark/summon/pull/240)

### Security
- Force golang.org/x/text to use v0.3.8
  [cyberark/summon#241](https://github.com/cyberark/summon/pull/241)
- Update aruba (0.6.2 -> 2.0.0), cucumber (2.0.0 -> 7.1.0) and other necessary
  dependencies in acceptance/Gemfile.lock
  [cyberark/summon#239](https://github.com/cyberark/summon/pull/239)
- Update golang.org/x/net to v0.0.0-20220923203811-8be639271d50
  [cyberark/summon#240](https://github.com/cyberark/summon/pull/240)

## [0.9.4] - 2022-08-18
### Security
- Replaced gopkg.in/yaml.v2 v2.2.2 with v2.2.8 to address
  SNYK-GOLANG-GOPKGINYAMLV2-1533594 and CVE-2019-11254
  [cyberark/summon#236](https://github.com/cyberark/summon/pull/236)

## [0.9.3] - 2022-06-15
### Changed
- Updated dependencies in go.mod (github.com/stretchr/testify -> 1.7.2,
  github.com/urfave/cli -> 1.22.9, golang.org/x/net -> v0.0.0-20220607020251-c690dde0001d,
  gopkg.in/yaml.v3 -> v3.0.1)
  [cyberark/summon#234](https://github.com/cyberark/summon/pull/234)

## [0.9.2] - 2022-05-31
### Security
- Update main and acceptance base images to Golang 1.17 to fix CVE-2022-0778 and CVE-2022-1292.
  [cyberark/summon#232](https://github.com/cyberark/summon/pull/232/)

## [0.9.1] - 2021-12-22
### Changed
- Update go to 1.17 & switch to github.com/urfave/cli
  from github.com/codegangsta/cli
  [cyberark/summon#226](https://github.com/cyberark/summon/pull/226)

## [0.9.0] - 2021-07-19

### Added
- Build for Apple M1 silicon.
  [cyberark/summon#216](https://github.com/cyberark/summon/issues/216)

### Added
- Addded portable mode for provider directory search. If now global provider directory is
  found providers are searched next to the `summon` executable in `<path_to_exe>/Providers/`
  [cyberark/summon#164](https://github.com/cyberark/summon/issues/164)

### Fixed
- Default provider path can be overridden via the `SUMMON_PROVIDER_PATH` environment variable,
  resolving an issue where providers cannot be found when installed via homebrew in a non-default location.
  [cyberark/summon#213](https://github.com/cyberark/summon/issues/213)

## [0.8.4] - 2021-05-04

### Added
- Adds apk package to the release artefacts.
  [cyberark/summon#209](https://github.com/cyberark/summon/issues/209)

## [0.8.3] - 2020-09-25

### Added
- Added preliminary support for building Solaris binaries.
  [cyberark/summon#173](https://github.com/cyberark/summon/issues/173)

### Fixed
- Use of a path for a provider via `--provider` CLI flag or `SUMMON_PROVIDER` env
  variable on Windows with `\` as path separators now correctly works.
  [cyberark/summon#167](https://github.com/cyberark/summon/issues/167)
- Fixed handling of errors in the install script.
  [cyberark/summon#171](https://github.com/cyberark/summon/issues/171)

## [0.8.2] - 2020-06-23
### Added
- Summon now supports a `--version-providers` flag to display the versions of installed providers.
  [cyberark/summon#138](https://github.com/cyberark/summon/issues/138)
- Summon supports a `--up` flag that searches for secrets.yml going up, starting from the
  current working directory. This allows the secrets.yml file to be at any directory depth in a
  project, and it is no longer required to be in the current working directory if not specified
  with the `-f` flag.
  [#122](https://github.com/cyberark/summon/issues/122)

## [0.8.1] - 2020-03-02
### Changed
- Added ability to support empty variables [#124](https://github.com/cyberark/summon/issues/124)

### Added
- Added better errors for unknown tags found in the yaml
- Added ability to set a default variable value with `default='<value>'` tag [#38](https://github.com/cyberark/summon/issues/38)

## [0.8.0] - 2019-09-20
### Changed
- To ensure cleanup of files on non-windows platforms we now remain resident
  until the child is killed or it exits [#106](https://github.com/cyberark/summon/issues/106)
- Updated base Golang version to 1.13
- Made Linux builds create static binaries [#65](https://github.com/cyberark/summon/issues/65)

### Added
- Added gitleaks configuration

### Fixed
- Fixed broken website links

## [0.7.0] - 2019-07-11
### Changed
- Updated yaml.v1 dependency to [yaml.v3](gopkg.in/yaml.v3) in part to address
  [cyberark/secretless-broker#785](https://github.com/cyberark/secretless-broker/issues/785)
- Updates goreleaser config to address deprecated sections

### Fixed
- Bumps `ffi` in the `acceptance/` directory to address [this CVE](https://nvd.nist.gov/vuln/detail/CVE-2018-1000201)

### Added
- Added CONTRIBUTING.md for contribution guidelines for the project, including
  contributor agreement

## [0.6.11] - 2019-01-09
### Changed
- Added exporting of `SUMMON_ENV` if `-e` flag is present. Closes[#92](https://github.com/cyberark/summon/issues/92).

## [0.6.10] - 2019-01-03
### Fixed
- Windows subprocess loading is again run with exec.Command. Closes[#88](https://github.com/cyberark/summon/issues/88).

### Changed
- Windows detection of 'Program Files' folder improved.

## [0.6.9] - 2018-12-07
### Changed
- Updated codebase to use [go v1.11 modules](https://github.com/golang/go/wiki/Modules).
- Updated acceptance tests to use an automated test image builds and no makefiles.
- Made subprocess loading take place through execve. Fixes [#83](https://github.com/cyberark/summon/issues/83).

## [0.6.8] - 2018-09-14
### Added
- `-I/--ignore-all` [flag](https://github.com/cyberark/summon#flags), [PR #78](https://github.com/cyberark/summon/pull/78)

## [0.6.7] - 2018-08-06
### Added
- deb and rpm packages

### Changed
- Update build/package process to use [goreleaser](https://github.com/goreleaser/goreleaser).

## [0.6.6] - 2018-02-06
### Changed
- stdout is no longer buffered inside summon. This should greatly decrease the memory footprint of long-running processes wrapped by summon. Closes [#63](https://github.com/cyberark/summon/issues/63).

## [0.6.5] - 2017-08-23
### Changed
- Improved Jenkins CI pipeline.
- Binaries are now built for more distributions (see `PLATFORMS` in [build.sh](build.sh)).
- Simpler docker-compose development environment.

## [0.6.4] - 2017-04-12
### Changed
- Don't rely on executable bit on the provider; instead provide descriptive error if it fails to run - [Issue #40](https://github.com/cyberark/summon/issues/40)

## [0.6.3] - 2017-03-13
### Fixed
- Summon now passes the child exit status to the caller - [PR #39](https://github.com/cyberark/summon/pull/39)

## [0.6.2] - 2017-01-23
### Added
- Added 'default' section support, this is an alias for 'common' - [PR #37](https://github.com/cyberark/summon/pull/37)

## [0.6.1] - 2016-12-19
### Added
- Support Boolean literals - [PR #35](https://github.com/cyberark/summon/pull/35)

## [0.6.0] - 2016-06-20
### Changed
- Write temporary files to home directory if possible

## [0.5.0] - 2016-06-08
### Added
- added `-e`/`--environment` flag

## [0.4.0] - 2016-03-01
### Changed
- **breaking change** Default provider path is now `/usr/local/lib/summon`.

## [0.3.3] - 2016-02-29
### Fixed
- Now fails more gracefully on unknown flags

## [0.3.2] - 2016-02-10
### Fixed
- `@SUMMONENVFILE` is now ensured to contain a trailing newline [GH-22](https://github.com/cyberark/summon/issues/22)

## [0.3.1] - 2016-02-03
### Fixed
- Integer values set in secrets.yml are now parsed correctly [GH-21](https://github.com/cyberark/summon/issues/21)

## [0.3.0] - 2015-08-21
### Changed
- Install bash completions if available
- Switch to tar.gz instead of .zip
- Try to find provider in the default path if just a name given
- Allow -p argument to override SUMMON_PROVIDER envar
- Check if provider exists and is executable

## [0.2.1] - 2015-06-29
### Fixed
- Improve provider path handling [5df0fde](https://github.com/cyberark/summon/commit/5df0fdeb182884371ad647d0a9493a5e07d3e0e4)

## [0.2.0] - 2015-06-23
### Added
- `@SUMMONENVFILE` for better Docker integration

### Fixed
- -D variable interpolation now plays nicely with the shell

## [0.1.2] - 2015-06-10
### Fixed
- Fix --help and --version flags

### Changed
- Vendor dependencies with Godep

## [0.1.1] - 2015-06-09
### Changed
- Attach stdin to allow running interactive processes wrapped with summon
- Changed name from 'cauldron' to 'summon'

## [0.1.0] - 2015-06-03
### Added
- Initial release

[Unreleased]: https://github.com/cyberark/summon/compare/v0.14.0...HEAD
[0.14.0]: https://github.com/cyberark/summon/compare/v0.13.1...v0.14.0
[0.13.1]: https://github.com/cyberark/summon/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/cyberark/summon/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/cyberark/summon/compare/v0.11.1...v0.12.0
[0.11.1]: https://github.com/cyberark/summon/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/cyberark/summon/compare/v0.10.10...v0.11.0
[0.10.10]: https://github.com/cyberark/summon/compare/v0.10.9...v0.10.10
[0.10.9]: https://github.com/cyberark/summon/compare/v0.10.8...v0.10.9
[0.10.8]: https://github.com/cyberark/summon/compare/v0.10.7...v0.10.8
[0.10.7]: https://github.com/cyberark/summon/compare/v0.10.6...v0.10.7
[0.10.6]: https://github.com/cyberark/summon/compare/v0.10.5...v0.10.6
[0.10.5]: https://github.com/cyberark/summon/compare/v0.10.4...v0.10.5
[0.10.4]: https://github.com/cyberark/summon/compare/v0.10.3...v0.10.4
[0.10.3]: https://github.com/cyberark/summon/compare/v0.10.2...v0.10.3
[0.10.2]: https://github.com/cyberark/summon/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/cyberark/summon/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/cyberark/summon/compare/v0.9.8...v0.10.0
[0.9.8]: https://github.com/cyberark/summon/compare/v0.9.7...v0.9.8
[0.9.7]: https://github.com/cyberark/summon/compare/v0.9.6...v0.9.7
[0.9.6]: https://github.com/cyberark/summon/compare/v0.9.5...v0.9.6
[0.9.5]: https://github.com/cyberark/summon/compare/v0.9.4...v0.9.5
[0.9.4]: https://github.com/cyberark/summon/compare/v0.9.3...v0.9.4
[0.9.3]: https://github.com/cyberark/summon/compare/v0.9.2...v0.9.3
[0.9.2]: https://github.com/cyberark/summon/compare/v0.9.1...v0.9.2
[0.9.1]: https://github.com/cyberark/summon/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/cyberark/summon/compare/v0.8.4...v0.9.0
[0.8.4]: https://github.com/cyberark/summon/compare/v0.8.3...v0.8.4
[0.8.3]: https://github.com/cyberark/summon/compare/v0.8.2...v0.8.3
[0.8.2]: https://github.com/cyberark/summon/compare/v0.8.1...v0.8.2
[0.8.1]: https://github.com/cyberark/summon/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/cyberark/summon/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/cyberark/summon/compare/v0.6.11...v0.7.0
[0.6.11]: https://github.com/cyberark/summon/compare/v0.6.10...v0.6.11
[0.6.10]: https://github.com/cyberark/summon/compare/v0.6.9...v0.6.10
[0.6.9]: https://github.com/cyberark/summon/compare/v0.6.8...v0.6.9
[0.6.8]: https://github.com/cyberark/summon/compare/v0.6.7...v0.6.8
[0.6.7]: https://github.com/cyberark/summon/compare/v0.6.6...v0.6.7
[0.6.6]: https://github.com/cyberark/summon/compare/v0.6.5...v0.6.6
[0.6.5]: https://github.com/cyberark/summon/compare/v0.6.4...v0.6.5
[0.6.4]: https://github.com/cyberark/summon/compare/v0.6.3...v0.6.4
[0.6.3]: https://github.com/cyberark/summon/compare/v0.6.2...v0.6.3
[0.6.2]: https://github.com/cyberark/summon/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/cyberark/summon/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/cyberark/summon/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/cyberark/summon/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/cyberark/summon/compare/v0.3.0...v0.4.0
[0.3.3]: https://github.com/cyberark/summon/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/cyberark/summon/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/cyberark/summon/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/cyberark/summon/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/cyberark/summon/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/cyberark/summon/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/cyberark/summon/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/cyberark/summon/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/cyberark/summon/releases/tag/v0.1.0
