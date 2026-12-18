# Forkejo

<img src="https://forkejo.org/forkejo/branding/raw/branch/main/logo.svg" alt="Forkejo logo" width="192">

Forkejo is a security-focused fork of [Forgejo](https://forgejo.org/) with security vulnerabilities fixed. It adopts best practices and follows code quality and correctness.

Forkejo releases are reproducible [by Hetzner, by Vultr](https://forkejo.org/forkejo-builds/rebuild/actions), [by GitHub](https://github.com/forkejo/forkejo/actions) (with provenance attested).

## Forkejo vs Forgejo

### Fixes

| Issue                                                                                                                  | Forkejo               | Forgejo                                                                                                              |
| ---------------------------------------------------------------------------------------------------------------------- | --------------------- | -------------------------------------------------------------------------------------------------------------------- |
| [#7](https://forkejo.org/forkejo/forkejo/issues/7) Migrated releases show hidden source code archives                  | Next release          | Not fixed                                                                                                            |
| [#15637](https://codeberg.org/forgejo/forgejo/issues/15637) Package settings show names of private repositories        | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15638](https://codeberg.org/forgejo/forgejo/issues/15638) Package settings link repositories without checking access | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15594](https://codeberg.org/forgejo/forgejo/pulls/15594) Failed package uploads leave temporary files                | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15596](https://codeberg.org/forgejo/forgejo/pulls/15596) Settings of deleted organizations stay in the database      | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15600](https://codeberg.org/forgejo/forgejo/pulls/15600) Incoming email blocks shutdown                              | v17.0.4-1, 2026-12-18 | Partly fixed in v17.0.4, 2026-12-17                                                                                  |
| [#12159](https://codeberg.org/forgejo/forgejo/issues/12159) Release form loses uploaded files after an error           | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#1](https://forkejo.org/forkejo/forkejo/issues/1) Package link API ignores public-only tokens                         | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#2](https://forkejo.org/forkejo/forkejo/issues/2) Package settings show IDs of private repositories                   | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#3](https://forkejo.org/forkejo/forkejo/issues/3) npm uploads reveal whether a private repository exists              | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#4](https://forkejo.org/forkejo/forkejo/issues/4) Activity feeds show permissions beyond the token                    | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#5](https://forkejo.org/forkejo/forkejo/issues/5) Package API shows linked private repositories to public-only tokens | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#6](https://forkejo.org/forkejo/forkejo/issues/6) Deploy keys act as the repository owner                             | v17.0.4-1, 2026-12-18 | Not fixed, same as Gitea [CVE-2026-79960](https://github.com/go-gitea/gitea/security/advisories/GHSA-7769-9pr9-m24h) |
| [Fortify cross-compiled binaries](https://forkejo.org/forkejo/forkejo/commit/2df1a549d0)                               | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [Keep the build host out of `licenses.txt`](https://forkejo.org/forkejo/forkejo/commit/ec1bfdce5a)                     | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [Run `go generate` for the build platform](https://forkejo.org/forkejo/forkejo/commit/9415336abe)                      | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |

### Planned fixes

| Issue                                                                                                                                  | Forkejo                    | Forgejo   |
| -------------------------------------------------------------------------------------------------------------------------------------- | -------------------------- | --------- |
| [#15635](https://codeberg.org/forgejo/forgejo/issues/15635) Public-only tokens of site admins can write to any public owner's packages | Not fixed                  | Not fixed |
| [#15636](https://codeberg.org/forgejo/forgejo/issues/15636) Public-only tokens work on packages of limited owners                      | Not fixed                  | Not fixed |
| [#15640](https://codeberg.org/forgejo/forgejo/issues/15640) Failed uploads disappear and cause a JavaScript error                      | Not fixed                  | Not fixed |
| Stricter checks of email addresses                                                                                                     | Not fixed                  | Not fixed |
| **Medium severity security vulnerability privately disclosed 2026-12-15**                                                              | Embargoed until 2026-12-20 | Not fixed |
| **Medium severity security vulnerability privately disclosed 2026-12-15**                                                              | Embargoed until 2026-12-20 | Not fixed |
| **Low severity security vulnerability privately disclosed 2026-12-15**                                                                 | Embargoed until 2026-12-20 | Not fixed |
| **Medium to high severity security vulnerability privately disclosed 2026-12-18**                                                      | Embargoed until 2026-12-25 | Not fixed |

The Forgejo columns were last checked on 2026-12-18. [PATCHES.md](.forkejo/PATCHES.md) lists every change with its branch.

### Infrastructure and signing

|                   | Forkejo                                                                | Forgejo                                                                                      |
| ----------------- | ---------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| Release builds    | Two computers must produce the same checksums                          | [No independent rebuild documented](https://forgejo.org/docs/latest/contributor/release/)    |
| Build environment | Images pinned by digest, no cache                                      | New Debian container for every job                                                           |
| Signing           | On the release manager's computer, never in CI                         | [In CI](https://forgejo.org/docs/latest/contributor/release/), on a private Forgejo instance |
| What is signed    | Checksums, release tags and every commit                               | Binaries and source archive                                                                  |
| Servers           | NixOS from signed commits, root filesystem in RAM, login with Touch ID | [Hetzner, Octopuce and Codeberg](https://code.forgejo.org/infrastructure/documentation)      |

[RELEASES.md](.forkejo/RELEASES.md) describes how releases are built, signed and verified.

## License

[GPLv3.0](LICENSE) or any later version.

## Pin of shame

<img src="https://forkejo.org/forkejo/forkejo/attachments/f1d76a9e-79a2-4faf-bbde-2c9fb5aba71e" alt="From my perspective the only clown here is you" width="400" />
<img src="https://forkejo.org/forkejo/forkejo/attachments/0b5c6411-aa09-46ab-8497-8aebfc46056e" alt="I'm 100% fine with insulting genAI fanboys for the record, though banning is preferrable; crystal reacted with 💯" width="400" />

don't forget Forgejo maintainers trade your security for their delusions
