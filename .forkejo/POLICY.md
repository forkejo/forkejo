# Policy

## Accepted

- Security fixes.
- Fixes for incorrect behavior: data loss, crashes, wrong permission checks, broken forms.
- Tests.
- Code quality changes that don't change behavior.
- Dependency updates that fix a security issue.

## Not accepted

- Changes to design, layout or wording.
- New features, settings or registries.
- Changed defaults.

Basic layout fixes may be accepted later under a separate label. Until then they stay out.

## Requirements for every change

- An issue in the fork's tracker that describes the problem.
- A test that fails without the change, unless the change can't be tested.
- A link to the upstream issue or pull request. Changes are offered upstream where possible: every change merged upstream is one less change the fork has to carry.
- An entry in [PATCHES.md](PATCHES.md).
- Signed commits.

A change is dropped from the fork once an equivalent change is merged upstream.
