# Releases

## Versions

A release is named after the upstream release it is based on, followed by a counter: `v17.0.4-1`, `v17.0.4-2`, then `v17.0.5-1` after upstream releases v17.0.5. Only stable upstream releases are used as a base, starting with v17.0.

The update checker reads the newest version of each supported release line from the TXT record of `release.forkejo.org`, separated by commas, for example `forgejo_versions=17.0.4-2`. Change the record after publishing a release.

**Releases up to v17.0.4-2 still ask Forgejo's feed.** Their admin dashboard recommends installing the newest Forgejo release, which would remove the fork's fixes. Don't follow that notice. Set `DOMAIN_ENDPOINT = release.forkejo.org` in the `[cron.update_checker]` section of `app.ini`, restart, and run the update checker once in the site administration under "Cron tasks".

## Reproducible builds

To rebuild a release with Podman or Docker, on amd64 or arm64:

```sh
git clone https://forkejo.org/forkejo/forkejo.git
cd forkejo
gpg --import .forkejo/KEYS
git verify-tag v17.0.4-2
.forkejo/reproduce.sh v17.0.4-2
```

`dist/reproduce/v17.0.4-2/SHA256SUMS` should then be identical to the `SHA256SUMS` of the release. Only `git verify-tag` checks the signature of the tag, `reproduce.sh` doesn't. The script:

- fetches only the release tag into an empty repository, because Go stamps another version into the binaries when it finds other tags;
- pins the images in `Dockerfile` to the digests in the tag's `.forkejo/reproduce.lock`;
- builds the amd64, arm64 and arm-6 binaries without cache or emulation, and compresses them with upstream's pinned `gxz`.

Three changes to upstream's build make the result independent of the build host: `fix/cross-build-fortify`, `fix/licenses-host-independent` and `fix/generate-host-arch` in [PATCHES.md](PATCHES.md).

Limits:

- The build installs Alpine's current packages, and Alpine keeps only the newest build of each, so older releases may stop matching. An archived toolchain is planned. If your checksums differ, first compare `build/buildinfo.txt` with the `buildinfo-*.txt` files of the release.
- All builders use the same images and the same Alpine, npm and Go module sources. Matching builds show that no builder changed the output, not that these inputs are clean.
- Only binaries are released, no container images or source tarballs.

## Verification

A release is signed and published only when these builds produce identical `SHA256SUMS`:

1. The release manager's own build.
2. One machine each at Hetzner and Vultr, rented for the job and started by [forkejo-builds/rebuild](https://forkejo.org/forkejo-builds/rebuild). That account owns nothing else, so neither the machines nor the service that rents them can change the fork or its releases.

`.forkejo/release.sh <tag> <own build>` compares these builds and signs `SHA256SUMS` only if they match. The release notes link to the runs at Hetzner and Vultr, and to GitHub's if it has attested the same files by then.

GitHub Actions is an independent check on top. On the [GitHub mirror](https://github.com/forkejo/forkejo), it rebuilds every release tag on amd64 and arm64 runners, attests the files it built, and compares them with the signed release after it is published. [Its runs](https://github.com/forkejo/forkejo/actions/workflows/reproduce.yml) are public and fail if the files differ. Releases don't wait for GitHub, so it can't hold up a security update.

Up to v17.0.5-1, a release also needed GitHub's build. Those runs finished before the release was published, so they don't compare the two, but `gh attestation verify` does. Two releases were published without all of the builds needed at the time:

- v17.0.3-1 was published after the release manager's own builds only. The other builders had matched it by 2026-12-16.
- The release manager's arm-6 build of v17.0.4-2 ran out of disk space. The published arm-6 files come from GitHub Actions, and Hetzner and Vultr matched them.

To check that GitHub Actions built a downloaded file:

```sh
gh attestation verify forgejo-17.0.4-2-linux-amd64.xz --repo forkejo/forkejo
```

## Signing

- Release tags and `SHA256SUMS` are signed with the release key `E373 BB05 98A0 1DB2 68E6  922E 65C1 1E53 1BDD 74DF` (`Forkejo Releases <releases@forkejo.org>`), in [KEYS](KEYS) and on keys.openpgp.org.
- The release key is separate from personal commit keys. Its primary key is kept offline in two encrypted backups, and releases are signed with a subkey.
- Signing happens on the release manager's computer, never in CI.
