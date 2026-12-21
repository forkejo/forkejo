# Policy

## Accepted

- Security fixes.
- Fixes for incorrect behavior: data loss, crashes, wrong permission checks, broken forms.
- Basic layout fixes, labeled `layout`: elements that overlap or touch, and spacing that differs from the same element elsewhere. They reuse markup and styles that Forgejo already has, and change no wording, colors or behavior.
- Tests.
- Code quality changes that don't change behavior.
- Dependency updates that fix a security issue.

## Not accepted

- Other changes to design, layout or wording.
- New features, settings or registries.
- Changed defaults.

## Requirements for every change

- An issue in the fork's tracker that describes the problem.
- A test that fails without the change, unless the change can't be tested.
- An entry in [PATCHES.md](PATCHES.md).
- Signed commits.

A change is dropped from the fork once an equivalent change is merged upstream.
