# Patches

Every change the fork carries on top of upstream. Status: `planned`, `merged` (in the fork), `dropped` (merged upstream).

| Branch | Problem | Upstream | Status |
|-|-|-|-|
| `meta/fork-docs` | Fork documentation in `.forkejo/` | – | merged |
| `meta/reproduce` | Script and pinned images for rebuilding releases | – | planned |
| `fix/cross-build-fortify` | Cross-compiled release binaries are not fortified | not filed yet | planned |
| `fix/licenses-host-independent` | `licenses.txt` depends on the build host's architecture | not filed yet | planned |
| `fix/generate-host-arch` | `go generate` runs target-platform generators under emulation | not filed yet | planned |
| `fix/packages-public-only-admin-override` | Site admins' public-only package tokens keep the admin override | [#15635](https://codeberg.org/forgejo/forgejo/issues/15635) | planned |
| `fix/packages-public-only-limited-owners` | Public-only tokens work on packages of limited owners | [#15636](https://codeberg.org/forgejo/forgejo/issues/15636) | planned |
| `fix/package-link-accessible-repositories` | Package settings show names of private repositories | [#15637](https://codeberg.org/forgejo/forgejo/issues/15637), [PR #15601](https://codeberg.org/forgejo/forgejo/pulls/15601) | planned |
| `fix/package-link-write-check` | Package settings link repositories without the write check | [#15638](https://codeberg.org/forgejo/forgejo/issues/15638) | planned |
| `fix/release-form-keep-uploads` | Failed release form loses uploaded files | [#12159](https://codeberg.org/forgejo/forgejo/issues/12159), [#12221](https://codeberg.org/forgejo/forgejo/issues/12221) | planned |
| `fix/failed-upload-kept` | Failed upload disappears and causes a JavaScript error | [#15640](https://codeberg.org/forgejo/forgejo/issues/15640) | planned |
