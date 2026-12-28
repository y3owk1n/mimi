---
name: mimi-file-issue
description: "Draft and file a GitHub issue for mimi that matches the repo's issue forms, with real diagnostics and nothing private in it. Use when asked to report a mimi bug, request a feature, or file an issue. For something that does not work and has no known cause yet, start with mimi-troubleshoot."
---

# Filing an issue for mimi

Issues go to `y3owk1n/mimi` through a form. `gh issue create` skips the checks of
the form, so check every required field yourself. You need no checkout.

## 1. Check that it is an issue

- **A question, config help, or a setup to share** belongs in
  [Discussions](https://github.com/y3owk1n/mimi/discussions), even when the user
  said issue. Offer that.
- **A bug with no diagnosis yet** goes through `mimi-troubleshoot` first. A
  missing Accessibility grant looks the same as a broken action.
- **Something already reported or fixed.** Search issues and pull requests in
  every state, and read the open `chore(main): release` pull request, which
  lists what is fixed and not released yet. Offer to comment on an open issue.
  For a fix, give the link and the release that has it.

  ```bash
  gh search issues --repo y3owk1n/mimi "<words>"
  gh search prs --repo y3owk1n/mimi "<words>"
  gh pr list -R y3owk1n/mimi --search "release in:title" --json number,title,body
  ```

## 2. Fill in the form

The form is the list of fields. Read it, and use each label as a heading:

```bash
curl -fsSL https://raw.githubusercontent.com/y3owk1n/mimi/main/.github/ISSUE_TEMPLATE/bug_report.yml
```

`feature_request.yml` is beside it.

**For a bug**, run these and paste what they print:

```bash
mimi --version
sw_vers
mimi doctor --report
```

An older mimi has no `--report`. Use `mimi doctor` there, and write the home
directory as `~` yourself. Then add what a maintainer needs to repeat it:

- The smallest list of steps, from a known state such as `mimi start` or one
  exact `mimi action` command.
- Whether the daemon was running, and whether the action also fails with `-v`,
  which leaves the daemon out.
- Only the config sections involved.

**For a feature**, describe the problem first and leave the solution out of that
field. The maintainer decides on the problem. Under alternatives, say whether a
hook with a shell command already solves it.
A new config key or command needs an example as the user would type it.

## 3. Take out what is private

The issue is public. Remove window titles, which `mimi query` and `mimi hooks
tail` print, the commands of hooks that the bug does not need, host names, and
paths with the user's name.

## 4. File it

Show the user the title and the whole body, and file only after they agree. The
title is one plain sentence with no `fix:` prefix and no full stop.

```bash
gh issue create -R y3owk1n/mimi --title "<title>" --label bug --body-file <draft>
```

The label is `bug` or `enhancement`, and only the form adds it by itself.

Without `gh`, or when it is not logged in, give the user the text of each field
and the link of the form:

- Bug: `https://github.com/y3owk1n/mimi/issues/new?template=bug_report.yml`
- Feature: `https://github.com/y3owk1n/mimi/issues/new?template=feature_request.yml`

## Completion

Done when every required field of the form has a real value, the user has agreed
to the text, and they have the link of the issue or the filled fields to paste.
