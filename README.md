# Forkejo

<img src="https://forkejo.org/forkejo/branding/raw/branch/main/logo.svg" alt="Forkejo logo" width="192">

Forkejo is a security-focused fork of [Forgejo](https://forgejo.org/), a self-hosted Git service. It adds only security fixes, correctness fixes, basic layout fixes and code quality improvements, and doesn't change Forgejo's features or defaults.

> [!IMPORTANT]
> After discussions with Forgejo's maintainers and the community, **Forkejo sets no more deadlines for security vulnerabilities** (and sorry for setting them in the first place!), including the critical one reported to Forgejo on 2026-12-22. Please let Forgejo's maintainers handle all security issues at their own pace, and follow the [official Forgejo announcements](https://matrix.to/#/#forgejo-announcements:matrix.org) for advisories. The reason for this decision: [Forgejo Security Team: Too much work, too few people](https://codeberg.org/forgejo/discussions/issues/514). Take care and have great upcoming holidays!

[Releases](https://forkejo.org/forkejo/forkejo/releases) are reproducible: [Hetzner, Vultr](https://forkejo.org/forkejo-builds/rebuild/actions) and [GitHub](https://github.com/forkejo/forkejo/actions) (with provenance attested) rebuild each one.

## Forkejo vs Forgejo

### Fixes

| Issue                                                                                                                                                       | Forkejo               | Forgejo                                                                                                              |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- | -------------------------------------------------------------------------------------------------------------------- |
| [#15594](https://codeberg.org/forgejo/forgejo/pulls/15594) Failed package uploads leave temporary files                                                     | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15596](https://codeberg.org/forgejo/forgejo/pulls/15596) **Security (low):** Settings of deleted organizations stay in the database                       | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#15637](https://codeberg.org/forgejo/forgejo/issues/15637) **Security (low):** Package settings show names of private repositories                         | v17.0.4-1, 2026-12-18 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10_2) on 2026-12-10                 |
| [#12159](https://codeberg.org/forgejo/forgejo/issues/12159) Release form loses uploaded files after an error                                                | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [Fortify cross-compiled binaries](https://forkejo.org/forkejo/forkejo/commit/2df1a549d0)                                                                    | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [Keep the build host out of `licenses.txt`](https://forkejo.org/forkejo/forkejo/commit/ec1bfdce5a)                                                          | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [Run `go generate` for the build platform](https://forkejo.org/forkejo/forkejo/commit/9415336abe)                                                           | v17.0.3-1, 2026-12-15 | Not fixed                                                                                                            |
| [#15638](https://codeberg.org/forgejo/forgejo/issues/15638) **Security (low):** Package settings link repositories without checking access                  | v17.0.4-1, 2026-12-18 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10_2) on 2026-12-10                 |
| [#15600](https://codeberg.org/forgejo/forgejo/pulls/15600) Incoming email blocks shutdown                                                                   | v17.0.4-1, 2026-12-18 | Partly fixed in v17.0.4, 2026-12-17                                                                                  |
| [#13](https://forkejo.org/forkejo/forkejo/issues/13) **Security (medium):** Users with write access can create protected tags by editing releases of others | v17.0.4-2, 2026-12-20 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-15) on 2026-12-15                   |
| [#14](https://forkejo.org/forkejo/forkejo/issues/14) **Security (medium):** OAuth2 applications of deleted organizations keep their access                  | v17.0.4-2, 2026-12-20 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-15) on 2026-12-15                   |
| [#15](https://forkejo.org/forkejo/forkejo/issues/15) **Security (low):** Composer metadata shows the URL of linked private repositories                     | v17.0.4-2, 2026-12-20 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-15) on 2026-12-15                   |
| [#5](https://forkejo.org/forkejo/forkejo/issues/5) **Security (low):** Package API shows linked private repositories to public-only tokens                  | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#6](https://forkejo.org/forkejo/forkejo/issues/6) **Security (medium):** Deploy keys act as the repository owner                                           | v17.0.4-1, 2026-12-18 | Not fixed, same as Gitea [CVE-2026-79960](https://github.com/go-gitea/gitea/security/advisories/GHSA-7769-9pr9-m24h) |
| [#3](https://forkejo.org/forkejo/forkejo/issues/3) **Security (low):** npm uploads reveal whether a private repository exists                               | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#2](https://forkejo.org/forkejo/forkejo/issues/2) **Security (low):** Package settings show IDs of private repositories                                    | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#4](https://forkejo.org/forkejo/forkejo/issues/4) **Security (low):** Activity feeds show permissions beyond the token                                     | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#1](https://forkejo.org/forkejo/forkejo/issues/1) **Security (low):** Package link API ignores public-only tokens                                          | v17.0.4-1, 2026-12-18 | Not fixed                                                                                                            |
| [#7](https://forkejo.org/forkejo/forkejo/issues/7) Migrated releases show hidden source code archives                                                       | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#8](https://forkejo.org/forkejo/forkejo/issues/8) **Security (low):** Users can take the no-reply address of another user                                  | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15636](https://codeberg.org/forgejo/forgejo/issues/15636) **Security (low):** Public-only tokens work on packages of limited owners                       | v17.0.4-2, 2026-12-20 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10) on 2026-12-10                   |
| [#15635](https://codeberg.org/forgejo/forgejo/issues/15635) **Security (low):** Public-only tokens of site admins can write to any public owner's packages  | v17.0.4-2, 2026-12-20 | Not fixed. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10) on 2026-12-10                   |
| [#15640](https://codeberg.org/forgejo/forgejo/issues/15640) Failed uploads disappear and cause a JavaScript error                                           | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#12](https://forkejo.org/forkejo/forkejo/issues/12) Searching for topics freezes the page without JIT                                                      | v17.0.4-2, 2026-12-20 | Not fixed                                                                                                            |
| [#15557](https://codeberg.org/forgejo/forgejo/pulls/15557) Descriptions of the SSH push mirror option and the trust models overlap or touch their labels    | Next release          | Not fixed                                                                                                            |
| [#15558](https://codeberg.org/forgejo/forgejo/pulls/15558) Some descriptions in the branch protection form are spaced differently from the rest             | Next release          | Not fixed                                                                                                            |

### Planned fixes

| Issue                                                                                                                                                                             | Forkejo                  | Forgejo   |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------ | --------- |
| **Security (medium to high):** [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-18) 2026-12-18                                                               | Fixed in a private build | Not fixed |
| **Security (medium):** 10 vulnerabilities, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-21) 2026-12-21                                                   | Fixed in a private build | Not fixed |
| **Security (high):** 4 vulnerabilities, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-21) 2026-12-21                                                      | Fixed in a private build | Not fixed |
| **Security (critical):** [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-22) 2026-12-22                                                                     | Fixed in a private build | Not fixed |
| [#20](https://forkejo.org/forkejo/forkejo/issues/20) **Security (low):** Public-only tokens reach teams of private organizations and list private organizations                   | Planned                  | Not fixed |
| [#21](https://forkejo.org/forkejo/forkejo/issues/21) **Security (low):** Public-only tokens can create user and organization webhooks that receive events of private repositories | Planned                  | Not fixed |
| [#22](https://forkejo.org/forkejo/forkejo/issues/22) **Security (low):** A site administrator's public-only token has owner access to every public repository                     | Planned                  | Not fixed |
| [#23](https://forkejo.org/forkejo/forkejo/issues/23) **Security (low):** The API checks the repository owner, not the caller, before adding a push mirror to a local path         | Planned                  | Not fixed |
| [#24](https://forkejo.org/forkejo/forkejo/issues/24) **Security (low):** The API returns SSH keys of other users and deploy keys by ID                                            | Planned                  | Not fixed |
| [#25](https://forkejo.org/forkejo/forkejo/issues/25) **Security (low):** The API shows the keys, followers and stars of private users to any signed-in user                       | Planned                  | Not fixed |
| [#26](https://forkejo.org/forkejo/forkejo/issues/26) **Security (low):** The current user's time entries, stopwatches and notifications show issues the caller can't read         | Planned                  | Not fixed |
| [#27](https://forkejo.org/forkejo/forkejo/issues/27) **Security (low):** The collaborator permission API shows private account details of the repository owner                    | Planned                  | Not fixed |
| [#28](https://forkejo.org/forkejo/forkejo/issues/28) **Security (low):** Reviews and merges ignore the limits of the token                                                        | Planned                  | Not fixed |
| [#29](https://forkejo.org/forkejo/forkejo/issues/29) **Security (low):** Organization API routes don't check the visibility of the organization                                   | Planned                  | Not fixed |
| [#30](https://forkejo.org/forkejo/forkejo/issues/30) **Security (low):** `GET /api/v1/orgs` doesn't check the scope of the token                                                  | Planned                  | Not fixed |
| [#31](https://forkejo.org/forkejo/forkejo/issues/31) **Security (low):** The pull request of a commit is returned to users who can't read pull requests                           | Planned                  | Not fixed |
| [#32](https://forkejo.org/forkejo/forkejo/issues/32) **Security (low):** The fork list ignores the limits of the token                                                            | Planned                  | Not fixed |
| [#33](https://forkejo.org/forkejo/forkejo/issues/33) **Security (low):** Users can delete their own time entries on issues of other repositories                                  | Planned                  | Not fixed |
| [#34](https://forkejo.org/forkejo/forkejo/issues/34) **Security (low):** Sudo works with site administrator tokens that don't have the admin scope                                | Planned                  | Not fixed |
| [#35](https://forkejo.org/forkejo/forkejo/issues/35) **Security (low):** Code comments of pending reviews can be read by other users                                              | Planned                  | Not fixed |
| [#36](https://forkejo.org/forkejo/forkejo/issues/36) **Security (low):** The subscriptions page lists issues of repositories the user can't read                                  | Planned                  | Not fixed |
| [#37](https://forkejo.org/forkejo/forkejo/issues/37) **Security (low):** Users with read access can set labels, milestones and assignees when they open issues and pull requests  | Planned                  | Not fixed |
| [#38](https://forkejo.org/forkejo/forkejo/issues/38) **Security (low):** Bulk issue actions need write access to only one of issues and pull requests                             | Planned                  | Not fixed |
| [#39](https://forkejo.org/forkejo/forkejo/issues/39) **Security (low):** Issue timelines show private issues and commits that reference them                                      | Planned                  | Not fixed |
| [#40](https://forkejo.org/forkejo/forkejo/issues/40) **Security (low):** Release summary cards show draft releases                                                                | Planned                  | Not fixed |
| [#41](https://forkejo.org/forkejo/forkejo/issues/41) **Security (low):** The web UI doesn't enforce the lock of issues for edits, reactions and reviews                           | Planned                  | Not fixed |
| [#42](https://forkejo.org/forkejo/forkejo/issues/42) **Security (low):** Repository project writers can reorder the columns of the owner's projects                               | Planned                  | Not fixed |
| [#43](https://forkejo.org/forkejo/forkejo/issues/43) **Security (low):** The organization permissions API reveals memberships of private organizations                            | Planned                  | Not fixed |
| [#44](https://forkejo.org/forkejo/forkejo/issues/44) **Security (low):** Activity feeds ignore unit permissions                                                                   | Planned                  | Not fixed |
| [#45](https://forkejo.org/forkejo/forkejo/issues/45) **Security (low):** Issue posters can delete or rename the attachments of other users' comments                              | Planned                  | Not fixed |
| [#46](https://forkejo.org/forkejo/forkejo/issues/46) **Security (low):** Label names of any repository leak through Actions events                                                | Planned                  | Not fixed |
| [#47](https://forkejo.org/forkejo/forkejo/issues/47) **Security (low):** CODEOWNERS requests reviews from teams of any organization                                               | Planned                  | Not fixed |
| [#48](https://forkejo.org/forkejo/forkejo/issues/48) **Security (low):** Authors of merged AGit pull requests can still change what the pull request shows                        | Planned                  | Not fixed |
| [#49](https://forkejo.org/forkejo/forkejo/issues/49) **Security (low):** Pushes to a wiki skip the server-side push checks                                                        | Planned                  | Not fixed |
| [#50](https://forkejo.org/forkejo/forkejo/issues/50) **Security (low):** Disabling the code unit doesn't stop cloning a public repository                                         | Planned                  | Not fixed |
| [#51](https://forkejo.org/forkejo/forkejo/issues/51) **Security (low):** LFS uploads without the batch API ignore `LFS_MAX_FILE_SIZE`                                             | Planned                  | Not fixed |
| [#52](https://forkejo.org/forkejo/forkejo/issues/52) **Security (low):** A failing LFS server leaks git processes on every mirror sync                                            | Planned                  | Not fixed |
| [#53](https://forkejo.org/forkejo/forkejo/issues/53) **Security (low):** LFS objects are linked across repositories without checking token restrictions                           | Planned                  | Not fixed |
| [#54](https://forkejo.org/forkejo/forkejo/issues/54) **Security (low):** With S3 storage, an empty upload stores an empty object under any LFS OID                                | Planned                  | Not fixed |
| [#55](https://forkejo.org/forkejo/forkejo/issues/55) **Security (low):** SSH-signed commits of non-collaborators are shown as trusted                                             | Planned                  | Not fixed |
| [#56](https://forkejo.org/forkejo/forkejo/issues/56) **Security (low):** Disabled site administrators keep access to the package registry                                         | Planned                  | Not fixed |
| [#57](https://forkejo.org/forkejo/forkejo/issues/57) **Security (low):** A TOTP code can be used twice by adding whitespace                                                       | Planned                  | Not fixed |
| [#58](https://forkejo.org/forkejo/forkejo/issues/58) **Security (low):** Wrong TOTP codes are not limited                                                                         | Planned                  | Not fixed |
| [#59](https://forkejo.org/forkejo/forkejo/issues/59) **Security (low):** OAuth2 authorization codes never expire                                                                  | Planned                  | Not fixed |
| [#60](https://forkejo.org/forkejo/forkejo/issues/60) **Security (low):** ActivityPub actors expose private repositories and users                                                 | Planned                  | Not fixed |
| [#61](https://forkejo.org/forkejo/forkejo/issues/61) **Security (low):** WebFinger shows users' email addresses to anonymous callers                                              | Planned                  | Not fixed |

The Forgejo columns were last checked on 2026-12-22. [PATCHES.md](.forkejo/PATCHES.md) lists every change with its branch.

### Infrastructure and signing

|                   | Forkejo                                                                                                              | Forgejo                                                                                      |
| ----------------- | -------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| Release builds    | All builders must produce the same checksums                                                                         | [No independent rebuild documented](https://forgejo.org/docs/latest/contributor/release/)    |
| Build environment | Images pinned by digest, no cache                                                                                    | Images by tag, new Debian container for every job                                            |
| Signing           | On the release manager's computer, primary key offline                                                               | [In CI](https://forgejo.org/docs/latest/contributor/release/), on a private Forgejo instance |
| What is signed    | Checksums, release tags and every commit                                                                             | Binaries and source archive                                                                  |
| Servers           | Hetzner, [NixOS](https://forkejo.org/forkejo/infra), root filesystem in RAM, admin SSH key protected with biometrics | [Hetzner, Octopuce and Codeberg](https://code.forgejo.org/infrastructure/documentation)      |

[RELEASES.md](.forkejo/RELEASES.md) describes how releases are built, signed and verified.

## License

[GPLv3.0](LICENSE) or any later version.

## Pin of shame

<img src="https://i.hloth.dev/f23e8d8bc6cfd3a35083942fa2077bf5.avif" alt="From my perspective the only clown here is you" width="400" />
<img src="https://i.hloth.dev/f7cd52c757774174098d0c32dbb26d32.avif" alt="I'm 100% fine with insulting genAI fanboys for the record, though banning is preferrable; crystal reacted with 💯" width="400" />

don't forget Forgejo maintainers trade your security for their delusions
