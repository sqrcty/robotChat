# robotChat

## Superpowers skills (vendored at `.dsh/skills/`)

This workspace vendors the [Superpowers](https://github.com/obra/superpowers) skill set — v7.0.2, commit `22f0b46` — into `.dsh/skills/`, the project skill root DSH scans with the highest local priority (`<project>/.dsh/skills/<name>/SKILL.md`). It was migrated byte-for-byte from the `shop-super` project.

**Load the `using-superpowers` skill before responding to a task.** It is the entry point that decides which other skill applies:

```text
skill({ name: "using-superpowers" })
```

Rules that hold in this workspace:

- Skill names are bare kebab-case (`brainstorming`, `systematic-debugging`, `writing-plans`). Upstream's `superpowers:` prefix was stripped during deployment.
- Process skills come first: new work → `brainstorming`, then `writing-plans`, then `subagent-driven-development` or `executing-plans`; a bug → `systematic-debugging`; before any completion claim → `verification-before-completion`.
- This file and direct user instructions outrank any skill. Skills outrank default behavior.
- Upstream's SessionStart hook has no DSH equivalent; `.dsh/skills/using-superpowers/references/dsh-tools.md` maps the tool assumptions the skills make (subagents, todos, shell, plan mode).

### Keeping it current

1. Re-copy `skills/*` from upstream into `.dsh/skills/`.
2. Strip `superpowers:` in `.md` files (`[regex]::Replace($text, 'superpowers:(?=[a-z])', '')`) so references match DSH's kebab-case ids. Write UTF-8 without BOM — Windows PowerShell 5.1 defaults to ANSI and corrupts em dashes and arrows.
3. Keep `references/dsh-tools.md` and the Platform Adaptation entry it is listed under; both are local additions.
4. Record the new version and commit in `.dsh/superpowers-upstream.json`.

Deployment provenance: `.dsh/superpowers-upstream.json`.
