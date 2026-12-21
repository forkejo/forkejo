# Forkejo

<img src="https://forkejo.org/forkejo/branding/raw/branch/main/logo.svg" alt="Forkejo logo" width="192">

Forkejo is a security-focused fork of [Forgejo](https://forgejo.org/) with security vulnerabilities fixed. It adopts best practices and follows code quality and correctness.

Forkejo releases are reproducible [by Hetzner, by Vultr](https://forkejo.org/forkejo-builds/rebuild/actions), [by GitHub](https://github.com/forkejo/forkejo/actions) (with provenance attested).

## Forkejo vs Forgejo

### Fixes

| Issue                                                                                                                                                       | Forkejo               | Forgejo                                                                                                              |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- | -------------------------------------------------------------------------------------------------------------------- |
| [#15594](https://codeberg.org/forgejo/forgejo/pulls/15594) Failed package uploads leave temporary files                                                     | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15596](https://codeberg.org/forgejo/forgejo/pulls/15596) **Security (low):** Settings of deleted organizations stay in the database                       | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15637](https://codeberg.org/forgejo/forgejo/issues/15637) **Security (low):** Package settings show names of private repositories                         | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#12159](https://codeberg.org/forgejo/forgejo/issues/12159) Release form loses uploaded files after an error                                                | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [Fortify cross-compiled binaries](https://forkejo.org/forkejo/forkejo/commit/2df1a549d0)                                                                    | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [Keep the build host out of `licenses.txt`](https://forkejo.org/forkejo/forkejo/commit/ec1bfdce5a)                                                          | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [Run `go generate` for the build platform](https://forkejo.org/forkejo/forkejo/commit/9415336abe)                                                           | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [#15638](https://codeberg.org/forgejo/forgejo/issues/15638) **Security (low):** Package settings link repositories without checking access                  | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15600](https://codeberg.org/forgejo/forgejo/pulls/15600) Incoming email blocks shutdown                                                                   | v17.0.4-1, 2026-12-18 | Partly fixed in v17.0.4, 2026-12-17                                                                                  |
| [#13](https://forkejo.org/forkejo/forkejo/issues/13) **Security (medium):** Users with write access can create protected tags by editing releases of others | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#14](https://forkejo.org/forkejo/forkejo/issues/14) **Security (medium):** OAuth2 applications of deleted organizations keep their access                  | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15](https://forkejo.org/forkejo/forkejo/issues/15) **Security (low):** Composer metadata shows the URL of linked private repositories                     | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#5](https://forkejo.org/forkejo/forkejo/issues/5) **Security (low):** Package API shows linked private repositories to public-only tokens                  | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#6](https://forkejo.org/forkejo/forkejo/issues/6) **Security (medium):** Deploy keys act as the repository owner                                           | v17.0.4-1, 2026-12-18 | Not fixed, same as Gitea [CVE-2026-79960](https://github.com/go-gitea/gitea/security/advisories/GHSA-7769-9pr9-m24h) |
| [#3](https://forkejo.org/forkejo/forkejo/issues/3) **Security (low):** npm uploads reveal whether a private repository exists                               | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#2](https://forkejo.org/forkejo/forkejo/issues/2) **Security (low):** Package settings show IDs of private repositories                                    | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#4](https://forkejo.org/forkejo/forkejo/issues/4) **Security (low):** Activity feeds show permissions beyond the token                                     | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#1](https://forkejo.org/forkejo/forkejo/issues/1) **Security (low):** Package link API ignores public-only tokens                                          | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#7](https://forkejo.org/forkejo/forkejo/issues/7) Migrated releases show hidden source code archives                                                       | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#8](https://forkejo.org/forkejo/forkejo/issues/8) **Security (low):** Users can take the no-reply address of another user                                  | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15636](https://codeberg.org/forgejo/forgejo/issues/15636) **Security (low):** Public-only tokens work on packages of limited owners                       | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15635](https://codeberg.org/forgejo/forgejo/issues/15635) **Security (low):** Public-only tokens of site admins can write to any public owner's packages  | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15640](https://codeberg.org/forgejo/forgejo/issues/15640) Failed uploads disappear and cause a JavaScript error                                           | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#12](https://forkejo.org/forkejo/forkejo/issues/12) Searching for topics freezes the page without JIT                                                      | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15557](https://codeberg.org/forgejo/forgejo/pulls/15557) Descriptions of the SSH push mirror option and the trust models overlap or touch their labels    | Next release          | Not fixed                                                                                                            |
| [#15558](https://codeberg.org/forgejo/forgejo/pulls/15558) Some descriptions in the branch protection form are spaced differently from the rest             | Next release          | Not fixed                                                                                                            |

### Planned fixes

| Issue                                                         | Forkejo                    | Forgejo   |
| ------------------------------------------------------------- | -------------------------- | --------- |
| **Security (medium to high):** privately disclosed 2026-12-18 | Embargoed until 2026-12-25 | Not fixed |

The Forgejo columns were last checked on 2026-12-20. [PATCHES.md](.forkejo/PATCHES.md) lists every change with its branch.

### Infrastructure and signing

|                   | Forkejo                                                                                                                | Forgejo                                                                                      |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| Release builds    | Multiple ephemeral VMs must produce the same checksums                                                                 | [No independent rebuild documented](https://forgejo.org/docs/latest/contributor/release/)    |
| Build environment | Images pinned by digest, no cache                                                                                      | New Debian container for every job                                                           |
| Signing           | Offline                                                                                                                | [In CI](https://forgejo.org/docs/latest/contributor/release/), on a private Forgejo instance |
| What is signed    | Checksums, release tags and every commit                                                                               | Binaries and source archive                                                                  |
| Servers           | [NixOS from signed commits](https://forkejo.org/forkejo/infra), root filesystem in RAM, keys protected with biometrics | [Hetzner, Octopuce and Codeberg](https://code.forgejo.org/infrastructure/documentation)      |

[RELEASES.md](.forkejo/RELEASES.md) describes how releases are built, signed and verified.

## License

[GPLv3.0](LICENSE) or any later version.

## Pin of shame

<img src="https://i.hloth.dev/f23e8d8bc6cfd3a35083942fa2077bf5.avif" alt="From my perspective the only clown here is you" width="400" />
<img src="https://i.hloth.dev/f7cd52c757774174098d0c32dbb26d32.avif" alt="I'm 100% fine with insulting genAI fanboys for the record, though banning is preferrable; crystal reacted with 💯" width="400" />

don't forget Forgejo maintainers trade your security for their delusions
