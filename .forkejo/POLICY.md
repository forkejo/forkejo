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

## Security vulnerabilities

- **Low severity:** filed publicly in the fork's tracker, then fixed and released like any other bug.
- **Medium severity and higher:** reported privately to Forgejo. The fork sets no deadlines. The fixes and their details are published once upstream has fixed all of them.
- A low-severity vulnerability whose fix or description would reveal one that is still private stays private with it.
- Until then, public commits, issues and release notes contain nothing about a private vulnerability except when it was reported and its severity.
- Private fixes are never committed in a clone that can push to a public repository. They are kept in a separate local repository that has no remotes and refuses to push.

## Requirements for every change

- An issue in the fork's tracker that describes the problem.
- A test that fails without the change, unless the change can't be tested.
- An entry in [PATCHES.md](PATCHES.md).
- Signed commits.

A change is dropped from the fork once an equivalent change is merged upstream.
