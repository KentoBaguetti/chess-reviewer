## Pull requests and commits

Kentaro recorded these preferences on 2026-11-17.

- Keep PRs small and focused. Aim for one or two changes or one cohesive set of closely related changes.
- Split independent fixes, features, refactors, and unrelated cleanup into separate PRs. Sharing a frontend or backend location alone does not make changes cohesive.
- Use small, meaningful commits. Keep independently reviewable steps in separate commits where practical.
- Include regression tests with their behavior changes and keep intermediate commits working.
- Review the full diff before opening a PR. Split the work if the diff has grown beyond a focused, reviewable change.

Follow these defaults unless Kentaro explicitly requests a different scope.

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

When a connected Obsidian vault is accessible, mirror the same information in its progress record. Reviewers should be able to assess the PR without opening the vault.

- **Context and branches.** Explain the concrete problem and resulting behavior so a reviewer can understand it without the conversation. Name the source and target branches. When keeping a vault record, also include the PR title, URL or number, current status, and the coding agent's prompt or goal with secrets omitted. Update the goal if the scope changes.
- **Agenda and completion.** Combine intended changes and acceptance checks in a checklist. Check implemented or verified items with a short explanation and relevant commit or file references. Leave pending browser and integration checks, blockers, and deferred work unchecked. Track implementation and verification separately.
- **Commits.** List short hashes and meaningful summaries of the reviewable steps.
- **Validation.** List the exact commands run and their outcomes. Include test counts, meaningful warnings, manual verification, and any pending checks. Judge completion by the required verification and report only checks that ran.
- **Limits, risks, and follow-up.** Record verification limits, material risks, scope boundaries, and concrete next steps. Identify which decisions came from Kentaro and which are assistant proposals. Track merge, deployment, and production verification separately.
- **Focus.** Describe the final implementation. Keep conversational history, abandoned design directions, and unsupported claims out of the description.
