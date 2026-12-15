# Branches

History is never rewritten. Upstream is merged into the fork, and fixes are merged into the fork's branches. Nothing is rebased, so signatures and links stay valid.

| Branch                                       | Contents                                                         |
| -------------------------------------------- | ---------------------------------------------------------------- |
| `upstream/forgejo`, `upstream/v17.0/forgejo` | Upstream, read-only                                              |
| `main`                                       | Upstream `forgejo` and all fixes                                 |
| `v17.0/forkejo`                              | Upstream release tags of v17.0 and the fixes that apply to v17.0 |
| `fix/<name>`, `meta/<name>`                  | One change each                                                  |

## Merging upstream

- `main`: merge `upstream/forgejo` after every upstream push.
- `v17.0/forkejo`: merge only upstream release tags (`v17.0.4`, …), never the head of `upstream/v17.0/forgejo`. That way `git diff v17.0.4 v17.0.4-1` contains only the fork's changes.

Upstream tags are not signed (they point directly at commits), so every merge message records the upstream commit. Before a release tag is merged, that commit is compared with the commit of upstream's signed source release.

```sh
git fetch upstream --tags
git switch main
git merge -S --no-ff upstream/forgejo -m "Merge upstream forgejo $(git rev-parse --short upstream/forgejo)"
```

Conflicts are resolved in the merge commit. Enable `git config rerere.enabled true` so a resolution is reused when the same conflict comes back.

## Adding a fix

1. Start the branch from the oldest commit it has to apply to. For a fix needed on `main` and on v17.0, that is the point where they split:
   ```sh
   git switch -c fix/<name> "$(git merge-base upstream/forgejo upstream/v17.0/forgejo)"
   ```
   If the fix doesn't apply to that commit, start it from `upstream/forgejo` and port it to v17.0 separately with `git cherry-pick -x`.
2. Commit the fix with a test, signed.
3. Merge it with `--no-ff` into `main` and into every release branch it applies to.
4. Add it to [PATCHES.md](PATCHES.md).

## Auditing

- All changes in a release: `git diff v17.0.3 v17.0.3-1`
- All commits in a release: `git log v17.0.3..v17.0.3-1`
- All changes on `main`: `git diff upstream/forgejo main` (right after merging upstream)
