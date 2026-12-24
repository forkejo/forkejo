# Policy

## Accepted

- Security fixes, and dependency updates that fix a security issue.
- Fixes for incorrect behavior: data loss, crashes, wrong permission checks, broken forms.
- Basic layout fixes, labeled `layout`: elements that overlap or touch, and spacing that differs from the same element elsewhere. They reuse Forgejo's markup and styles, and change no wording, colors or behavior.
- Security hardening of existing features. It may add a form or API field, but no settings, database migrations or changed defaults.
- Code quality changes that don't change behavior.
- Tests.

## Not accepted

- Other new features, and new settings or registries.
- Changed defaults, except that the update checker looks for Forkejo's releases.
- Other changes to design, layout or wording.

## Security vulnerabilities

- **Low severity:** filed in the fork's public tracker, then fixed and released like any other bug.
- **Medium severity and higher:** reported privately to Forgejo, without a deadline. The fixes and their details are published only once upstream has fixed all of them.
- **Already published by Gitea:** fixed and released right away at any severity, with a link to Gitea's pull request or advisory.
- A low-severity vulnerability stays private if its fix or description would reveal a private one.
- The fork publishes only the number, severity, report date and status of vulnerabilities that are still private.
- Private fixes are kept in a separate local repository that has no remotes and refuses to push.

## Requirements

- An issue, pull request or advisory that describes the problem, in the fork's tracker, Forgejo's or Gitea's.
- A test that fails without the change, unless it can't be tested.
- An entry in [PATCHES.md](PATCHES.md).
- Signed commits.

A change is dropped once upstream merges an equivalent one.
