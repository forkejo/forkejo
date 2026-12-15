# Patches

Every change the fork carries on top of upstream. Status: `planned`, `merged` (in the fork), `dropped` (merged upstream).

| Branch | Problem | Upstream | Status |
|-|-|-|-|
| `meta/fork-docs` | Fork documentation in `.forkejo/` | – | merged |
| `meta/ci` | Rebuilds releases on GitHub Actions and attests the result | – | merged |
| `meta/readme` | README of the fork | – | merged |
| `meta/reproduce` | Script and pinned images for rebuilding releases | – | merged |
| `fix/cross-build-fortify` | Cross-compiled release binaries are not fortified | – | merged |
| `fix/licenses-host-independent` | `licenses.txt` depends on the build host's architecture | – | merged |
| `fix/generate-host-arch` | `go generate` runs target-platform generators under emulation | – | merged |
| `fix/package-link-accessible-repositories` | Package settings show names of private repositories | [#15637](https://codeberg.org/forgejo/forgejo/issues/15637), [PR #15601](https://codeberg.org/forgejo/forgejo/pulls/15601) (closed) | merged |
| `fix/package-link-write-check` | Package settings link repositories without the write check | [#15638](https://codeberg.org/forgejo/forgejo/issues/15638) | merged |
| `fix/package-buffer-temp-file` | Failed uploads of large packages leave temporary files behind | [PR #15594](https://codeberg.org/forgejo/forgejo/pulls/15594) (closed) | merged |
| `fix/org-delete-user-settings` | Settings of deleted organizations, including private package signing keys, stay in the database | [PR #15596](https://codeberg.org/forgejo/forgejo/pulls/15596) (closed) | merged |
| `fix/user-setting-cache-eviction` | Deleting a user setting can leave the old value in the cache. Nothing in Forgejo deletes a setting this way yet | [PR #15593](https://codeberg.org/forgejo/forgejo/pulls/15593) (closed) | merged |
| `fix/release-form-keep-uploads` | Failed release form loses uploaded files | [#12159](https://codeberg.org/forgejo/forgejo/issues/12159), [#12221](https://codeberg.org/forgejo/forgejo/issues/12221), [PR #15642](https://codeberg.org/forgejo/forgejo/pulls/15642) (closed) | merged |
| `fix/incoming-email-shutdown` | Shutdown hangs while incoming email is being fetched, or when the mail server doesn't respond | [PR #15600](https://codeberg.org/forgejo/forgejo/pulls/15600) (closed), partly fixed in [PR #15622](https://codeberg.org/forgejo/forgejo/pulls/15622) | merged |
| `fix/packages-public-only-admin-override` | Site admins' public-only package tokens keep the admin override | [#15635](https://codeberg.org/forgejo/forgejo/issues/15635) | planned |
| `fix/packages-public-only-limited-owners` | Public-only tokens work on packages of limited owners | [#15636](https://codeberg.org/forgejo/forgejo/issues/15636) | planned |
| `fix/failed-upload-kept` | Failed upload disappears and causes a JavaScript error | [#15640](https://codeberg.org/forgejo/forgejo/issues/15640) | planned |
| `fix/noreply-address-claim` | With email confirmation off, users can register another user's no-reply address and take over the attribution of their commits | – | planned |
