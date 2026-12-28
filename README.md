# Forkejo

<img src="https://forkejo.org/forkejo/branding/raw/branch/main/logo.svg" alt="Forkejo logo" width="192">

Forkejo is a security-focused fork of [Forgejo](https://forgejo.org/), a self-hosted Git service. It adds only security fixes and bug fixes. Forkejo does not contribute to Forgejo's features or defaults.

> [!IMPORTANT]
> After discussions with Forgejo's maintainers and the community, **Forkejo sets no more deadlines for security vulnerabilities** (and sorry for setting them in the first place!), including the critical one reported to Forgejo on 2026-12-22. Please let Forgejo's maintainers handle all security issues at their own pace, and follow the [official Forgejo announcements](https://matrix.to/#/#forgejo-announcements:matrix.org) for advisories. The reason for this decision: [Forgejo Security Team: Too much work, too few people](https://codeberg.org/forgejo/discussions/issues/514). Take care and have great upcoming holidays!

[Releases](https://forkejo.org/forkejo/forkejo/releases) are reproducible: [Hetzner, Vultr](https://forkejo.org/forkejo-builds/rebuild/actions) and [GitHub](https://github.com/forkejo/forkejo/actions) (with provenance attested) rebuild each one.

## Forkejo vs Forgejo

### Fixes

Private fixes are published [once Forgejo has fixed all of them](.forkejo/POLICY.md#security-vulnerabilities).

The Forkejo column shows the first release with the fix. [PATCHES.md](.forkejo/PATCHES.md) lists every change with its branch, including fixes that aren't released yet. The Forgejo columns were last checked on 2026-12-25.

#### Critical severity

| Issue                                                                                                     | Forkejo               | Forgejo          |
| --------------------------------------------------------------------------------------------------------- | --------------------- | ---------------- |
| ~~1 vulnerability, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-22) 2026-12-22~~ | v17.0.5-1, 2026-12-23 | Fixed in v17.0.5 |

#### High severity

| Issue                                                                                                                  | Forkejo                  | Forgejo   |
| ---------------------------------------------------------------------------------------------------------------------- | ------------------------ | --------- |
| 1 vulnerability (medium to high), [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-18) 2026-12-18 | Fixed in a private build | Not fixed |
| 4 vulnerabilities, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-21) 2026-12-21                | Fixed in a private build | Not fixed |
| 1 vulnerability, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-24) 2026-12-24                  | Fixed in a private build | Not fixed |

#### Medium severity

| Issue                                                                                                                                                                                                                      | Forkejo                         | Forgejo   |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------- | --------- |
| [#6](https://forkejo.org/forkejo/forkejo/issues/6) Deploy keys act as the repository owner. Same as Gitea [CVE-2026-79960](https://github.com/go-gitea/gitea/security/advisories/GHSA-7769-9pr9-m24h)                      | v17.0.4-1, 2026-12-18           | Not fixed |
| [#13](https://forkejo.org/forkejo/forkejo/issues/13) Users with write access can create protected tags by editing releases of others. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-15) 2026-12-15 | v17.0.4-2, 2026-12-20           | Not fixed |
| [#14](https://forkejo.org/forkejo/forkejo/issues/14) OAuth2 applications of deleted organizations keep their access. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-15) 2026-12-15                  | v17.0.4-2, 2026-12-20           | Not fixed |
| 10 vulnerabilities, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-21) 2026-12-21                                                                                                                   | Fixed in a private build        | Not fixed |
| 8 vulnerabilities, [privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-24) 2026-12-24                                                                                                                    | 6 of 8 fixed in a private build | Not fixed |
| [Gitea #40804](https://github.com/go-gitea/gitea/pull/40804) LFS servers can crash the instance during migrations and mirror syncs                                                                                         | v17.0.5-1, 2026-12-23           | Not fixed |
| [Gitea #40804](https://github.com/go-gitea/gitea/pull/40804) Migrations and mirrors give access to LFS objects of other repositories                                                                                       | v17.0.5-1, 2026-12-23           | Not fixed |
| [Gitea #40790](https://github.com/go-gitea/gitea/pull/40790) Container tag lists allocate memory for any requested size                                                                                                    | v17.0.5-1, 2026-12-23           | Not fixed |
| [Gitea #40790](https://github.com/go-gitea/gitea/pull/40790) The notifications page allocates memory for any requested size                                                                                                | v17.0.5-1, 2026-12-23           | Not fixed |
| [Gitea #39991](https://github.com/go-gitea/gitea/pull/39991), [Gitea #40808](https://github.com/go-gitea/gitea/pull/40808) Repository administrators can get the stored credentials of pull mirrors                        | v17.0.5-1, 2026-12-23           | Not fixed |
| [Gitea #40807](https://github.com/go-gitea/gitea/pull/40807) Deactivated users can activate their account again                                                                                                            | v17.0.5-1, 2026-12-23           | Not fixed |
| [Gitea CVE-2026-154305](https://github.com/go-gitea/gitea/security/advisories/GHSA-55cc-42g6-4gp4) Approvals still count after a push undoes changes                                                                       | v17.0.5-1, 2026-12-23           | Not fixed |

#### Low severity

| Issue                                                                                                                                                                                                                                                                           | Forkejo               | Forgejo                   |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- | ------------------------- |
| [Fortify cross-compiled binaries](https://forkejo.org/forkejo/forkejo/commit/2df1a549d0)                                                                                                                                                                                        | v17.0.3-1, 2026-12-15 | Not fixed                 |
| [Keep the build host out of `licenses.txt`](https://forkejo.org/forkejo/forkejo/commit/ec1bfdce5a)                                                                                                                                                                              | v17.0.3-1, 2026-12-15 | Not fixed                 |
| [Run `go generate` for the build platform](https://forkejo.org/forkejo/forkejo/commit/9415336abe)                                                                                                                                                                               | v17.0.3-1, 2026-12-15 | Not fixed                 |
| [Forgejo #15596](https://codeberg.org/forgejo/forgejo/pulls/15596) Settings of deleted organizations stay in the database                                                                                                                                                       | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [Forgejo #15637](https://codeberg.org/forgejo/forgejo/issues/15637) Package settings show names of private repositories. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10_2) 2026-12-10, publishing approved by Forgejo 2026-12-12                      | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [Forgejo #15638](https://codeberg.org/forgejo/forgejo/issues/15638) Package settings link repositories without checking access. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10_2) 2026-12-10, publishing approved by Forgejo 2026-12-12               | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [#5](https://forkejo.org/forkejo/forkejo/issues/5) Package API shows linked private repositories to public-only tokens                                                                                                                                                          | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [#3](https://forkejo.org/forkejo/forkejo/issues/3) npm uploads reveal whether a private repository exists                                                                                                                                                                       | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [#2](https://forkejo.org/forkejo/forkejo/issues/2) Package settings show IDs of private repositories                                                                                                                                                                            | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [#4](https://forkejo.org/forkejo/forkejo/issues/4) Activity feeds show permissions beyond the token                                                                                                                                                                             | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [#1](https://forkejo.org/forkejo/forkejo/issues/1) Package link API ignores public-only tokens                                                                                                                                                                                  | v17.0.4-1, 2026-12-18 | Not fixed                 |
| [#15](https://forkejo.org/forkejo/forkejo/issues/15) Composer metadata shows the URL of linked private repositories. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-15) 2026-12-15                                                                       | v17.0.4-2, 2026-12-20 | Not fixed                 |
| [#8](https://forkejo.org/forkejo/forkejo/issues/8) Users can take the no-reply address of another user                                                                                                                                                                          | v17.0.4-2, 2026-12-20 | Not fixed                 |
| [Forgejo #15636](https://codeberg.org/forgejo/forgejo/issues/15636) Public-only tokens work on packages of limited owners. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10) 2026-12-10, publishing approved by Forgejo 2026-12-12                      | v17.0.4-2, 2026-12-20 | Not fixed                 |
| [Forgejo #15635](https://codeberg.org/forgejo/forgejo/issues/15635) Public-only tokens of site admins can write to any public owner's packages. [Privately disclosed](https://forkejo.org/forkejo/disclosures#2026-12-10) 2026-12-10, publishing approved by Forgejo 2026-12-12 | v17.0.4-2, 2026-12-20 | Not fixed                 |
| [#20](https://forkejo.org/forkejo/forkejo/issues/20) Public-only tokens reach teams of private organizations and list private organizations                                                                                                                                     | Not fixed             | Not fixed                 |
| [#21](https://forkejo.org/forkejo/forkejo/issues/21) Public-only tokens can create user and organization webhooks that receive events of private repositories                                                                                                                   | Not fixed             | Not fixed                 |
| [#22](https://forkejo.org/forkejo/forkejo/issues/22) A site administrator's public-only token has owner access to every public repository                                                                                                                                       | Not fixed             | Not fixed                 |
| [#23](https://forkejo.org/forkejo/forkejo/issues/23) The API checks the repository owner, not the caller, before adding a push mirror to a local path                                                                                                                           | Not fixed             | Not fixed                 |
| [#24](https://forkejo.org/forkejo/forkejo/issues/24) The API returns SSH keys of other users and deploy keys by ID                                                                                                                                                              | Not fixed             | Not fixed                 |
| [#25](https://forkejo.org/forkejo/forkejo/issues/25) The API shows the keys, followers and stars of private users to any signed-in user                                                                                                                                         | Not fixed             | Not fixed                 |
| [#26](https://forkejo.org/forkejo/forkejo/issues/26) The current user's time entries, stopwatches and notifications show issues the caller can't read                                                                                                                           | Not fixed             | Not fixed                 |
| [#27](https://forkejo.org/forkejo/forkejo/issues/27) The collaborator permission API shows private account details of the repository owner                                                                                                                                      | Not fixed             | Not fixed                 |
| [#28](https://forkejo.org/forkejo/forkejo/issues/28) Reviews and merges ignore the limits of the token                                                                                                                                                                          | Not fixed             | Not fixed                 |
| [#29](https://forkejo.org/forkejo/forkejo/issues/29) Organization API routes don't check the visibility of the organization                                                                                                                                                     | Not fixed             | Not fixed                 |
| [#30](https://forkejo.org/forkejo/forkejo/issues/30) `GET /api/v1/orgs` doesn't check the scope of the token                                                                                                                                                                    | Not fixed             | Not fixed                 |
| [#31](https://forkejo.org/forkejo/forkejo/issues/31) The pull request of a commit is returned to users who can't read pull requests                                                                                                                                             | Not fixed             | Not fixed                 |
| [#32](https://forkejo.org/forkejo/forkejo/issues/32) The fork list ignores the limits of the token                                                                                                                                                                              | Not fixed             | Not fixed                 |
| [#33](https://forkejo.org/forkejo/forkejo/issues/33) Users can delete their own time entries on issues of other repositories                                                                                                                                                    | Not fixed             | Not fixed                 |
| [#34](https://forkejo.org/forkejo/forkejo/issues/34) Sudo works with site administrator tokens that don't have the admin scope                                                                                                                                                  | Not fixed             | Not fixed                 |
| [#35](https://forkejo.org/forkejo/forkejo/issues/35) Code comments of pending reviews can be read by other users                                                                                                                                                                | Not fixed             | Not fixed                 |
| [#36](https://forkejo.org/forkejo/forkejo/issues/36) The subscriptions page lists issues of repositories the user can't read                                                                                                                                                    | Not fixed             | Not fixed                 |
| [#37](https://forkejo.org/forkejo/forkejo/issues/37) Users with read access can set labels, milestones and assignees when they open issues and pull requests                                                                                                                    | Not fixed             | Not fixed                 |
| [#38](https://forkejo.org/forkejo/forkejo/issues/38) Bulk issue actions need write access to only one of issues and pull requests                                                                                                                                               | Not fixed             | Not fixed                 |
| [#39](https://forkejo.org/forkejo/forkejo/issues/39) Issue timelines show private issues and commits that reference them                                                                                                                                                        | Not fixed             | Not fixed                 |
| [#40](https://forkejo.org/forkejo/forkejo/issues/40) Release summary cards show draft releases                                                                                                                                                                                  | Not fixed             | Not fixed                 |
| [#41](https://forkejo.org/forkejo/forkejo/issues/41) The web UI doesn't enforce the lock of issues for edits, reactions and reviews                                                                                                                                             | Not fixed             | Not fixed                 |
| [#42](https://forkejo.org/forkejo/forkejo/issues/42) Repository project writers can reorder the columns of the owner's projects                                                                                                                                                 | Not fixed             | Not fixed                 |
| [#43](https://forkejo.org/forkejo/forkejo/issues/43) The organization permissions API reveals memberships of private organizations                                                                                                                                              | Not fixed             | Not fixed                 |
| [#44](https://forkejo.org/forkejo/forkejo/issues/44) Activity feeds ignore unit permissions                                                                                                                                                                                     | Not fixed             | Not fixed                 |
| [#45](https://forkejo.org/forkejo/forkejo/issues/45) Issue posters can delete or rename the attachments of other users' comments                                                                                                                                                | Not fixed             | Not fixed                 |
| [#46](https://forkejo.org/forkejo/forkejo/issues/46) Label names of any repository leak through Actions events                                                                                                                                                                  | Not fixed             | Not fixed                 |
| [#47](https://forkejo.org/forkejo/forkejo/issues/47) CODEOWNERS requests reviews from teams of any organization                                                                                                                                                                 | Not fixed             | Not fixed                 |
| [#48](https://forkejo.org/forkejo/forkejo/issues/48) Authors of merged AGit pull requests can still change what the pull request shows                                                                                                                                          | Not fixed             | Not fixed                 |
| [#49](https://forkejo.org/forkejo/forkejo/issues/49) Pushes to a wiki skip the server-side push checks                                                                                                                                                                          | Not fixed             | Not fixed                 |
| [#50](https://forkejo.org/forkejo/forkejo/issues/50) Disabling the code unit doesn't stop cloning a public repository                                                                                                                                                           | Not fixed             | Not fixed                 |
| [#51](https://forkejo.org/forkejo/forkejo/issues/51) LFS uploads without the batch API ignore `LFS_MAX_FILE_SIZE`                                                                                                                                                               | Not fixed             | Not fixed                 |
| [#52](https://forkejo.org/forkejo/forkejo/issues/52) A failing LFS server leaks memory on every mirror sync                                                                                                                                                                     | Not fixed             | Not fixed                 |
| [#53](https://forkejo.org/forkejo/forkejo/issues/53) LFS objects are linked across repositories without checking token restrictions                                                                                                                                             | Not fixed             | Not fixed                 |
| [#54](https://forkejo.org/forkejo/forkejo/issues/54) With S3 storage, an empty upload stores an empty object under any LFS OID                                                                                                                                                  | Not fixed             | Not fixed, will be in v18 |
| [#55](https://forkejo.org/forkejo/forkejo/issues/55) SSH-signed commits of non-collaborators are shown as trusted. Forgejo pull request: [#15434](https://codeberg.org/forgejo/forgejo/pulls/15434)                                                                             | Not fixed             | Not fixed                 |
| [#56](https://forkejo.org/forkejo/forkejo/issues/56) Disabled site administrators keep access to the package registry                                                                                                                                                           | Not fixed             | Not fixed                 |
| [#57](https://forkejo.org/forkejo/forkejo/issues/57) A TOTP code can be used twice by adding whitespace                                                                                                                                                                         | Not fixed             | Not fixed                 |
| [#58](https://forkejo.org/forkejo/forkejo/issues/58) Wrong TOTP codes are not limited                                                                                                                                                                                           | Not fixed             | Not fixed                 |
| [#59](https://forkejo.org/forkejo/forkejo/issues/59) OAuth2 authorization codes never expire                                                                                                                                                                                    | Not fixed             | Not fixed                 |
| [#60](https://forkejo.org/forkejo/forkejo/issues/60) ActivityPub actors expose private repositories and users                                                                                                                                                                   | Not fixed             | Not fixed                 |
| [#61](https://forkejo.org/forkejo/forkejo/issues/61) WebFinger shows users' email addresses to anonymous callers                                                                                                                                                                | Not fixed             | Not fixed                 |

#### Bugs

| Issue                                                                                                                     | Forkejo               | Forgejo                             |
| ------------------------------------------------------------------------------------------------------------------------- | --------------------- | ----------------------------------- |
| [Forgejo #15594](https://codeberg.org/forgejo/forgejo/pulls/15594) Failed package uploads leave temporary files           | v17.0.4-1, 2026-12-18 | Not fixed                           |
| [Forgejo #12159](https://codeberg.org/forgejo/forgejo/issues/12159) Release form loses uploaded files after an error      | v17.0.4-1, 2026-12-18 | Not fixed                           |
| [Forgejo #15600](https://codeberg.org/forgejo/forgejo/pulls/15600) Incoming email blocks shutdown                         | v17.0.4-1, 2026-12-18 | Partly fixed in v17.0.4, 2026-12-17 |
| [#7](https://forkejo.org/forkejo/forkejo/issues/7) Migrated releases show hidden source code archives                     | v17.0.4-2, 2026-12-20 | Not fixed                           |
| [Forgejo #15640](https://codeberg.org/forgejo/forgejo/issues/15640) Failed uploads disappear and cause a JavaScript error | v17.0.4-2, 2026-12-20 | Partly fixed, will be in v18        |
| [#12](https://forkejo.org/forkejo/forkejo/issues/12) Searching for topics freezes the page without JIT                    | v17.0.4-2, 2026-12-20 | Not fixed                           |

#### Layout

**Deprioritized, security fixes and bugs always come first.**

| Issue                                                                                                                                                            | Forkejo               | Forgejo   |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- | --------- |
| [Forgejo #15557](https://codeberg.org/forgejo/forgejo/pulls/15557) Descriptions of the SSH push mirror option and the trust models overlap or touch their labels | v17.0.5-1, 2026-12-23 | Not fixed |
| [Forgejo #15558](https://codeberg.org/forgejo/forgejo/pulls/15558) Some descriptions in the branch protection form are spaced differently from the rest          | v17.0.5-1, 2026-12-23 | Not fixed |

### Infrastructure and signing

|                   | Forkejo                                                                                                              | Forgejo                                                                                      |
| ----------------- | -------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| Release builds    | The release manager's, Hetzner's and Vultr's builds must produce the same checksums                                  | [No independent rebuild documented](https://forgejo.org/docs/latest/contributor/release/)    |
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
