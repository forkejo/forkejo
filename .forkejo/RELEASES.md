# Releases

## Versions

A release is named after the upstream release it is based on, followed by a counter: `v17.0.3-1`, `v17.0.3-2`, then `v17.0.4-1` after upstream releases v17.0.4. Only stable upstream releases are used as a base, starting with v17.0.

Forgejo parses its version with `hashicorp/go-version`, which treats `17.0.3-1` as a pre-release that sorts before `17.0.3`. The update checker therefore has to use the fork's own release feed instead of upstream's.

## Reproducible builds

Upstream builds its release binaries with the `build-env` stage of `Dockerfile` on amd64 runners: amd64 natively, arm64 and arm-6 cross-compiled with `xx`. The binaries contain no build times or paths.

Upstream's signed `forgejo-17.0.3-linux-amd64` (`f9188d19…`) was rebuilt bit for bit on an arm64 Mac, cross-compiling to amd64, from a repository that held only the `v17.0.3` tag. Upstream's `Dockerfile` needed two changes for that: `fortify-headers` in the target sysroot, and the `@esbuild/linux-arm64` line of `licenses.txt` renamed to upstream's `@esbuild/linux-x64`. The build still matched with generators built for the build platform.

The fork removes these differences between build hosts:

- `fix/cross-build-fortify`: cross-compiled C code was not fortified, because the target sysroot had no `fortify-headers`.
- `fix/licenses-host-independent`: `licenses.txt` listed the build host's platform-specific packages. The fork leaves them out, so its `licenses.txt`, and with it every binary, differs from upstream's.
- `fix/generate-host-arch`: `go generate` ran generators built for the target platform, under emulation.
- The version comes from `git describe`, and Go stamps a pseudo-version based on the newest `v0` or `v1` tag it finds, so the build has to see the release tag and no other tags.

`.forkejo/reproduce.sh <tag>` rebuilds a release:

1. Fetches only the tag into an empty repository and checks that `git describe` gives the tag. It doesn't check the tag's signature: do that first with `git verify-tag`.
2. Replaces the images in `Dockerfile` with the digests in the tag's `.forkejo/reproduce.lock`, and stops if an image used up to the `build-env` stage is not pinned. `data.forgejo.org` deletes replaced images, so a missing one is pulled from Docker Hub by the same digest.
3. Builds `linux/amd64`, `linux/arm64` and `linux/arm/v6` without cache, with Podman or Docker. Nothing runs under emulation.
4. Compresses each binary with upstream's pinned `gxz`, and writes `.sha256` files and `SHA256SUMS`.
5. Records the Go, Node, npm and Alpine package versions of each build in `build/buildinfo.txt`.

On 2026-12-14 an arm64 Mac (Podman 5.6 VM) and an amd64 Debian 13 machine (rootless Podman 5.4) rebuilt a test tag with all of the above and produced identical `SHA256SUMS` for all six files. Each machine built its own architecture natively and cross-compiled the others.

Alpine keeps only the newest build of each package and publishes each architecture separately, so the `apk add` steps in `Dockerfile` install whatever is current. Builds match only when the package lists in `build/buildinfo.txt` match: compare those first when builds differ. Rebuilding an older release needs an archived toolchain image, which is planned.

All builders take their inputs from the same places: the image digests named by the tag's own lock file, and the current Alpine, npm and Go module sources. Matching builds show that no builder changed the output and that the output doesn't depend on the build host. They don't show that these shared inputs are clean.

Container images and the source tarball are not covered yet.

## Verification

A release is published only when these builds produce identical `SHA256SUMS`:

1. A local build by the release manager.
2. Two machines rented for a single job, one at Hetzner and one at Vultr, started by [forkejo-builds/rebuild](https://forkejo.org/forkejo-builds/rebuild) on the fork's forge. That account owns nothing else, so neither the machines nor the service that rents them can change the fork or its releases.
3. GitHub Actions on the GitHub mirror, on amd64 and arm64 runners, which also publishes artifact attestations. Release tags have to be pushed to the mirror for this.

To check that a downloaded file matches what GitHub Actions built from the release tag:

```sh
gh attestation verify forgejo-17.0.3-1-linux-amd64.xz --repo forkejo/forkejo
```

v17.0.3-1 was published after the local build only. GitHub Actions rebuilt it on 2026-12-15, and Hetzner and Vultr (Debian 12, Podman 4.3) on 2026-12-16, and all matched its signed `SHA256SUMS`.

v17.0.4-1 was published on 2026-12-18 after all builds matched: the local build on an arm64 Mac, Hetzner, Vultr, and GitHub Actions on amd64 and arm64 runners.

v17.0.4-2 was published on 2026-12-20 after all builds matched: Hetzner, Vultr, and GitHub Actions on amd64 and arm64 runners. The local build on an arm64 Mac matched for amd64 and arm64, but ran out of disk space three times on arm-6, so the published arm-6 files are those built by GitHub Actions.

Once the toolchain is archived, the GitHub mirror also rebuilds published releases on a schedule and reports any difference.

## Signing

- Release tags are signed with `git tag -s`.
- `SHA256SUMS` is signed with GPG.
- The release key is separate from personal commit keys. Its primary key is kept offline in two encrypted backups, and only a signing subkey is used for releases. Signing happens on the release manager's computer after all builds match, never in CI.
- The release key is `E373 BB05 98A0 1DB2 68E6  922E 65C1 1E53 1BDD 74DF` (`Forkejo Releases <releases@forkejo.org>`). Its public key is in [KEYS](KEYS) and on keys.openpgp.org.
