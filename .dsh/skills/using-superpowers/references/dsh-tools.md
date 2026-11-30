# DeepSeek Harness (DSH) tool reference

When a skill's step names a tool from another harness, keep the step's intent and use the DSH equivalent below.

## Skills

- Load a skill with the `skill` tool using the bare kebab-case name: `skill({ name: "brainstorming" })`. There is no `superpowers:` prefix in DSH.
- Bundled skills live in `<project>/.dsh/skills/<name>/`. The loading result reports that directory as the base for relative `references/`, `scripts/`, and `assets/` paths.
- A skill body is not shared with subagents. Anything a skill says to hand a subagent must be copied into the subagent prompt.

## Dispatching work

- `subagent` starts one child agent with its own context and returns only its final answer; `subagent_fork` seeds that child with the current conversation, so use it when the child needs this session's context.
- `send_message` steers a running child, `list_agents` shows the tree, `wait_agent` blocks for input.
- `workflow` runs a JavaScript orchestration over many subagents (stages, pipelines, per-item fan-out, structured results). Use it for broad parallel work and plain subagents for one or two delegations.
- This is the substrate for `dispatching-parallel-agents`, `subagent-driven-development`, and the review dispatch in `requesting-code-review`/`receiving-code-review`.

## Tracking

- `todo_write` holds the checklist a skill asks you to create. One in-progress item when work is serial; several only when they genuinely run in parallel.

## Files and shell

- `read`, `write`, `edit`, `glob`, and `grep` are the first-party file tools; prefer them over shell equivalents. `read`/`write`/`edit` also drive DSH's instruction and skill invalidation, so shell redirection is the worse path.
- `pwsh` runs PowerShell on Windows; there is no Bash tool. Separate commands with `;`, read environment variables as `$env:NAME`, and use `-ErrorAction`/`Get-ChildItem`/`Select-String` rather than POSIX utilities. Shell scripts written for bash need a PowerShell translation or `git bash`.
- Destructive operations need the resolved absolute path checked first; `Remove-Item`/`Copy-Item`, not `rm`/`cp`.

## Plans and questions

- Plan mode exists in DSH; `exit_plan_mode` presents a plan for approval.
- `ask_user_question` asks the human to choose; use it where a skill stops on an unresolved decision instead of guessing.
- `web_search`/`web_fetch` supply external facts; `present` publishes finished files for the user.

## Session start

- DSH has no SessionStart hook, so upstream's hook-injected bootstrap is replaced by the project `AGENTS.md`, which tells the agent to load `using-superpowers` first.
