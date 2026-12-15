# Forkejo

<img src="https://forkejo.org/forkejo/branding/raw/branch/main/logo.svg" alt="Forkejo logo" width="192">

Forkejo is a security-focused fork of [Forgejo](https://forgejo.org/) with security vulnerabilities fixed. It adopts best practices and follows code quality and correctness.

## Forkejo vs Forgejo

### Fixed in v17.0.3-1

| Forkejo                                                                                             | Forgejo        |
| --------------------------------------------------------------------------------------------------- | -------------- |
| C code in the arm64 and arm-6 binaries is hardened with `_FORTIFY_SOURCE`, like in the amd64 binary | No issue or PR |
| The list of licenses inside the binary no longer depends on the computer that built it              | No issue or PR |
| Building for another architecture no longer runs code generators under emulation                    | No issue or PR |

### Fixed in the next release

| Forkejo                                                                                                         | Forgejo                                                                                                                                                                                                     |
| --------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Package settings list only repositories that you can access. They showed names of private repositories          | [#15637](https://codeberg.org/forgejo/forgejo/issues/15637), open. Proposed in [#15601](https://codeberg.org/forgejo/forgejo/pulls/15601)                                                                   |
| Linking a package to a repository in the web interface requires write access to the repository, like in the API | [#15638](https://codeberg.org/forgejo/forgejo/issues/15638), open                                                                                                                                           |
| Failed uploads of large packages don't leave temporary files behind, which could fill the disk                  | Not fixed. Proposed in [#15594](https://codeberg.org/forgejo/forgejo/pulls/15594)                                                                                                                           |
| Deleting an organization also deletes its settings, including the private keys that sign its packages           | Not fixed. Proposed in [#15596](https://codeberg.org/forgejo/forgejo/pulls/15596)                                                                                                                           |
| Shutdown doesn't hang when incoming email is being fetched or the mail server doesn't respond                   | Partly fixed in [#15622](https://codeberg.org/forgejo/forgejo/pulls/15622), merged on 2026-12-12 and not released yet. Proposed in [#15600](https://codeberg.org/forgejo/forgejo/pulls/15600) on 2026-12-10 |
| Uploaded files stay in the release form when saving the release fails                                           | [#12159](https://codeberg.org/forgejo/forgejo/issues/12159) and [#12221](https://codeberg.org/forgejo/forgejo/issues/12221), open. Proposed in [#15642](https://codeberg.org/forgejo/forgejo/pulls/15642)   |

### Planned fixes

| Forkejo                                                                                                       | Forgejo                                                           |
| ------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| A site admin's access token that is limited to public packages can't be used to change other owners' packages | [#15635](https://codeberg.org/forgejo/forgejo/issues/15635), open |
| Access tokens that are limited to public packages don't work on packages of owners with limited visibility    | [#15636](https://codeberg.org/forgejo/forgejo/issues/15636), open |
| A file that fails to upload stays in the upload box instead of disappearing with a JavaScript error           | [#15640](https://codeberg.org/forgejo/forgejo/issues/15640), open |
| Stricter checks of the email addresses that users can add                                                     | No issue or PR                                                    |

The Forgejo column was last checked on 2026-12-15. [PATCHES.md](.forkejo/PATCHES.md) lists every change with its branch.

Three more security vulnerabilities have been discovered and are waiting for triage by Forgejo's security team.

### Infrastructure and signing

| Forkejo                                                                                                                                                                                                                                                                                                        | Forgejo                                                                                                                                                                                                |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Each release is built on two computers, an arm64 Mac and an amd64 Linux machine, and the checksums have to match. Anyone can repeat the build with [one script](.forkejo/reproduce.sh)                                                                                                                         | A release can be rebuilt with `make reproduce-build`. The [release process](https://forgejo.org/docs/latest/contributor/release/) doesn't mention an independent rebuild before publishing             |
| Builds start without a cache, from container images pinned by their digest                                                                                                                                                                                                                                     | Builds run in CI, in a Debian container that is created for each job and destroyed afterwards                                                                                                          |
| Checksums are signed on the release manager's computer, never in CI. The primary key is kept offline, and releases are signed with a subkey                                                                                                                                                                    | Binaries are signed in CI with a subkey, on a separate Forgejo instance that [isn't publicly accessible](https://forgejo.org/docs/latest/contributor/release/)                                         |
| Release tags and all of the fork's commits are signed                                                                                                                                                                                                                                                          | Release tags are lightweight, so they can't be signed. Commits don't have to be signed                                                                                                                 |
| The server runs NixOS. Its whole system is described in one configuration, where every change is a signed commit. The root filesystem is in RAM, so changes made by hand disappear after a reboot. Logging in requires an SSH key that can't leave the admin's Secure Enclave and asks for Touch ID every time | CI runs on a Debian server at Hetzner, a virtual machine at Octopuce and a machine at Codeberg, according to the [infrastructure documentation](https://code.forgejo.org/infrastructure/documentation) |

[RELEASES.md](.forkejo/RELEASES.md) describes how releases are built, signed and verified.

## License

[GPLv3.0](LICENSE) or any later version.
