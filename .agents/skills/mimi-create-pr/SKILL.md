---
name: mimi-create-pr
description: "Commit finished work and open a mimi pull request: the just gate, a title written for the changelog, and the PR template filled honestly. Use when asked to commit, open a PR, or ship work in this repo."
---

# Committing and opening a PR in mimi

The repo squash-merges with the PR title as the commit subject and an empty
body. The title is the line Release Please puts in the public changelog, and
nothing else on the branch reaches a user.

## Rules for every commit and PR

- **Write it as project history.** Commit messages, trailers, branch names,
  titles, and bodies leave out Claude, Anthropic, AI, `Co-Authored-By`, and
  "Generated with". This overrides any default attribution.
- **Raise a breaking change in the PR body only.** Use the plain type, with no
  `!` before the colon and no `BREAKING CHANGE:` footer. Release Please bumps
  the version on those, and that call is the maintainer's.
- **Stage by path.** Working trees hold local files such as a built `bin/`. Name
  each path of this change, then check `git status --short` for strays.
- **Work on a branch** off `main`, named `<type>/<short-summary>`, such as
  `fix/space-swipe-timing`.

## 1. Run the gate

```bash
just fmt && just lint && just vet && just build && just test
```

CI also runs `just fmt-check` for Objective-C and `just test-all` for races.
Run `fmt-check` when you touched `internal/native/`, `internal/systray/`, or
`internal/permissions/`. For docs only, `just fmt && just lint` is enough, and
the PR body says so. Open the PR once the gate passes.

## 2. Commit

`<type>(<optional scope>): <subject>`, imperative, lowercase, no full stop.

- **Write the subject for a mimi user.** `fix(space): wait for the dock swipe to
  settle before moving the window` tells them something, and `fix: update
  space.go` does not.
- **Types in the changelog:** `feat`, `fix`, `perf`, `revert`, `improve`,
  `experiment`, `docs`. Hidden: `refactor`, `test`, `chore`, `ci`, `build`,
  `style`. `release-please-config.json` decides.
- **The scope is the subsystem**, as in `git log --oneline -20`. Join several
  with commas, and leave it out for a change across the repo.
- **The body says why** and what behaves differently, wrapped at 72 characters,
  with `Closes #123` when it fixes an issue.
- **One logical change for each commit and PR.** A diff that needs two types
  needs two PRs.

## 3. Open the PR

Fill `.github/pull_request_template.md` in a file and pass it with
`gh pr create --body-file`.

- Tick one box under Type of Change, the one that matches the title.
- Tick the checklist items you did. For one that does not apply, tick it and
  add `(N/A, <reason>)`. "Tests pass" means `just test` exited 0 in this tree.
- Write `None.` under Related Issues when there are none.
- Add a screenshot or a recording when what the user sees changes.

**The description** is two or three short paragraphs and opens with `This PR
<verb>`. Say what was wrong and what is true now, in behaviour, without naming
functions, files, or types:

- Bad: `Changes moveWindowToSpace in space_darwin.m`
- Good: `This PR fixes windows landing on the wrong display when moved across
  spaces.`

Trade-offs, measurements, and rejected options go under Additional Context.

**A change to what a user writes or types** gets its own section, even with the
docs updated: config keys, commands, flags, hook names, and the `mimi_*`
variables. Name each one as typed, with its default, and say whether existing
configs keep working. Add a short example.

**A change that may break someone** gets its own section too: what breaks, for
whom, and what they do about it. That covers a removed or renamed option, a new
default, another exit code or output format, and other variables in a hook. It
also covers timing, order, or macOS support of anything on private SkyLight
APIs or dock swipes. When you are not sure, write "potentially breaking if".

## 4. Check it, then follow CI

- Search the commits, the title, and the body for `claude`, `anthropic`,
  `co-authored`, `generated with`, `!:`, and `BREAKING CHANGE`. Fix any hit.
- Read the diff once more and confirm that the body names every changed key,
  command, flag, and hook.
- Watch `gh pr checks`, and fix failures and review comments with new commits.

## Completion

Done when the PR is open after a passing gate, the search in step 4 finds
nothing, and every required check on the PR has passed.
