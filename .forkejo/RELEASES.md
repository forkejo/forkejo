# Releases

## Versions

A release is named after the upstream release it is based on, followed by a counter: `v17.0.3-1`, `v17.0.3-2`, then `v17.0.4-1` after upstream releases v17.0.4. Only stable upstream releases are used as a base, starting with v17.0.

Forgejo parses its version with `hashicorp/go-version`, which treats `17.0.3-1` as a pre-release that sorts before `17.0.3`. The update checker therefore has to use the fork's own release feed instead of upstream's.

## Reproducible builds

Status: not done yet. Upstream's release builds are not reproducible:

- Binaries are built with `xgo@latest`, an unpinned build tool and toolchain image.
- Builds don't use `-trimpath` or `SOURCE_DATE_EPOCH`.
- Container images start from base image tags that change over time.

Planned:

- Pin `xgo` and its image, Go and Node by exact version and digest.
- Build with `-trimpath -buildvcs=false` and `SOURCE_DATE_EPOCH` set to the commit time of the release tag.
- Create tarballs with a fixed file order, time and owner.
- Build container images from digest-pinned base images with BuildKit's timestamp rewriting.
- Provide `make reproduce VERSION=<version>` to rebuild a release in a pinned container.

## Verification

A release is published only when these three builds produce identical files:

1. The fork's own forge runner.
2. GitHub Actions on the GitHub mirror, which also publishes artifact attestations.
3. A local build by the release manager.

The GitHub mirror also rebuilds published releases on a schedule and reports any difference.

## Signing

- Release tags are signed with `git tag -s`.
- `SHA256SUMS` is signed with GPG.
- The release key is separate from personal commit keys. Its primary key is kept offline in two encrypted backups, and only a signing subkey is used for releases. Signing happens on the release manager's computer after all builds match, never in CI.
- The release key is `E373 BB05 98A0 1DB2 68E6  922E 65C1 1E53 1BDD 74DF` (`Forkejo Releases <releases@forkejo.org>`). Its public key is in [KEYS](KEYS) and on keys.openpgp.org.
