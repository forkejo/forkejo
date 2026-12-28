# Branches

Merge upstream and fixes, never rebase them, and don't force-push published branches, so that signatures and links stay valid.

| Branch                                     | Contents                                                       |
| ------------------------------------------ | -------------------------------------------------------------- |
| `main`                                     | Upstream's `forgejo` branch and all fixes                      |
| `v17.0/forkejo`                            | Upstream's v17.0 release tags and the fixes that apply to them |
| `fix/<name>`, `test/<name>`, `meta/<name>` | A fix, a test, or the fork's own files                         |

The commands below need upstream as a remote:

```sh
git remote add upstream https://codeberg.org/forgejo/forgejo.git
git fetch upstream --tags
```

## Merging upstream

`main` merges `upstream/forgejo` after every upstream push:

```sh
git switch main
git merge -S --no-ff upstream/forgejo
```

`v17.0/forkejo` merges only upstream's release tags, never the head of `upstream/v17.0/forgejo`, so that a diff against the tag shows only the fork's changes. Upstream doesn't sign its tags: before merging one, compare it with upstream's signed source release.

If upstream raises `issueIndexerLatestVersion`, set it one higher than the fork's last released value. Otherwise existing issue indexes are not rebuilt.

## Adding a fix

1. Start the branch where `main` and v17.0 split, so that it can be merged into both:
   ```sh
   git switch -c fix/<name> "$(git merge-base upstream/forgejo upstream/v17.0/forgejo)"
   ```
   If the fix doesn't apply there, start from `upstream/forgejo` and port it to v17.0 with `git cherry-pick -x`.
2. Merge it with `--no-ff` into `main` and every release branch it applies to.

Every fix also has to meet the [requirements](POLICY.md#requirements).

## Auditing

```sh
git diff v17.0.4 v17.0.4-2       # all changes in a release
git log v17.0.4..v17.0.4-2       # their commits
git diff upstream/forgejo...main # all changes on main
```
