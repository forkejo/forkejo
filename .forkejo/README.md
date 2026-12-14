# Forkejo

Forkejo is a fork of [Forgejo](https://forgejo.org) that follows upstream closely and adds only security fixes, correctness fixes and code quality improvements. It doesn't change Forgejo's design, features or defaults.

Goals:

- Merge every upstream change as soon as possible.
- Keep the difference to upstream small, reviewed and easy to audit: for every release, `git diff v<upstream> v<upstream>-<n>` shows all of it.
- Publish releases that are reproducible, signed, and verified by two independent builders.

Documents in this directory:

- [POLICY.md](POLICY.md): what is accepted into the fork.
- [BRANCHES.md](BRANCHES.md): branches, merging upstream, and how fixes are added.
- [RELEASES.md](RELEASES.md): versions, reproducible builds, signing and verification.
- [PATCHES.md](PATCHES.md): every change the fork carries, with its status upstream.

The rest of the repository is upstream Forgejo. Its license (GPL-3.0-or-later) applies to the fork as well.
