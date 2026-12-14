## Pull requests and commits

Kentaro recorded these preferences on 2026-11-17.

- Keep PRs small and focused. Aim for one or two changes or one cohesive set of closely related changes.
- Split independent fixes, features, refactors, and unrelated cleanup into separate PRs. Sharing a frontend or backend location alone does not make changes cohesive.
- Use small, meaningful commits. Keep independently reviewable steps in separate commits where practical.
- Include regression tests with their behavior changes and keep intermediate commits working.
- Review the full diff before opening a PR. Split the work if the diff has grown beyond a focused, reviewable change.

Follow these defaults unless Kentaro explicitly requests a different scope.

### Branch cleanup

- When a task is finished, delete its local branch and the same-named branch on `origin` after verifying that the work merged into the intended target. For squash or rebase merges, verify the merged PR and its final head commit. Never infer the remote branch to delete from the local upstream.
- Keep branches with unmerged changes, new commits, open or dependent PRs, or ongoing work in another worktree. Never delete the default branch, protected branches, or shared integration branches. Closing a PR without merging does not authorize deletion.
- If the finished branch is checked out, switch to the default branch only when the working tree is clean. Verify cleanup and report any branch retained and why.

### PR titles and prefixes

Start the PR title and the first line of its description with the same lowercase tags in square brackets. Use exactly one primary type, chosen by the main purpose of the change. Keep the same tags on the squash merge commit title.

| Type | Use for |
| --- | --- |
| `[feature]` | New functionality |
| `[bug-fix]` | Correcting unintended behavior |
| `[refactor]` | Restructuring code while preserving behavior |
| `[performance]` | Improving speed, memory use, or resource efficiency |
| `[design]` | Improving layout, styling, or user experience |
| `[docs]` | Writing or updating documentation |
| `[test]` | Adding or improving tests |
| `[build]` | Build tooling, packaging, or installation |
| `[ci]` | Continuous integration or delivery workflows |
| `[security]` | Addressing security issues or strengthening protections |
| `[dependencies]` | Updating or maintaining dependencies |
| `[chore]` | Repository maintenance outside the other categories |
| `[revert]` | Undoing a previous change |

Optionally add a scope such as `[frontend]`, `[backend]`, or `[engine]` after the type. For incompatible changes, you may add `[breaking]` as the last tag. Keep tags together and leave one space before the summary.

- **Title** — `[bug-fix][engine] Handle Stockfish timeouts`
- **Description opening** — `[bug-fix][engine] Stop analysis when Stockfish times out so the next job can start.`
- **Without a scope** — `[docs] Simplify the Chess Lab README`
- **With a breaking change** — `[feature][backend][breaking] Replace single-game imports with a batch API`

### PR descriptions and vault records

Always include the full review record in the GitHub PR description, even when an Obsidian vault is available. After the prefixed opening line, include sections for context and branches, agenda and completion, commits, validation, and limits, risks, and follow-up. Keep the description current as work progresses.

When a connected Obsidian vault is accessible, mirror the same information in the active PR note until closure. Reviewers should be able to assess the PR without opening the vault.

- **Context and branches.** Explain the concrete problem and resulting behavior so a reviewer can understand it without the conversation. Name the source and target branches. When keeping a vault record, also include the PR title, URL or number, current status, and the coding agent's prompt or goal with secrets omitted. Update the goal if the scope changes.
- **Agenda and completion.** Combine intended changes and acceptance checks in a checklist. Check implemented or verified items with a short explanation and relevant commit or file references. Leave pending browser and integration checks, blockers, and deferred work unchecked. Track implementation and verification separately.
- **Commits.** List short hashes and meaningful summaries of the reviewable steps.
- **Validation.** List the exact commands run and their outcomes. Include test counts, meaningful warnings, manual verification, and any pending checks. Judge completion by the required verification and report only checks that ran.
- **Limits, risks, and follow-up.** Record verification limits, material risks, scope boundaries, and concrete next steps. Identify which decisions came from Kentaro and which are assistant proposals. Track merge, deployment, and production verification separately.
- **Focus.** Describe the final implementation. Keep conversational history, abandoned design directions, and unsupported claims out of the description.

### Project tracking in Obsidian

Kentaro chose this workflow on 2026-12-14. Start at `second-brain/projects/chess-lab/Chess Lab.md` when the vault is available. Keep the dashboard focused on current state, open work, blockers and next checks.

- Keep vision, roadmap and build plan in `Planning/`. Explain how the system works in `Engineering/`. Record significant choices, their rationale, trade-offs and sources in `Decisions/`. Link them from the dashboard. Put dated handoffs in `Archive/Session Handoffs.md`.
- GitHub holds the full review history. While a PR is open or in draft, mirror the review record in `Active/PR <number> — <short title>.md` with `status: open`, the repository, PR link and goal. Reuse records by repository and number. Reconcile at session start and after PR work.
- On confirmed closure, update the relevant engineering and decision notes with lasting knowledge. Remove the active dashboard link and carry forward unfinished checks. Distinguish a merge into the actual target from closure without merge. Verify deployment and live behavior independently.
- Use the closure date in Vancouver time for `Archive/YYYY-MM.md`. Add one concise entry per PR with date, outcome, target branch, change, validation, outstanding work and links to GitHub, the topic and any preserved record. Update existing entries without duplication. A closed PR discovered without a local record only needs a summary.
- Mark the full note `status: closed` with outcome, closure date, target and merge SHA if applicable. Set `archived: true`, `archived_date` and `reason`. Move it to `second-brain/_archive/projects/chess-lab/Active/`, preserving links. Keep existing legacy archives in place. If reopened, restore the note to `Active/`, clear closure metadata, restore the dashboard link and mark the earlier summary superseded.
- If GitHub is unavailable, preserve the last confirmed state. If the vault is unavailable, continue the work and report the pending sync. Tracking never authorizes a GitHub merge or closure.
