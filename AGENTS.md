## Pull requests and commits

Kentaro recorded these preferences on 2026-11-17.

- Keep PRs small and focused. Aim for one or two changes or one cohesive set of closely related changes.
- Split independent fixes, features, refactors, and unrelated cleanup into separate PRs. Sharing a frontend or backend location alone does not make changes cohesive.
- Use small, meaningful commits. Keep independently reviewable steps in separate commits where practical.
- Include regression tests with their behavior changes and keep intermediate commits working.
- Review the full diff before opening a PR. Split the work if the diff has grown beyond a focused, reviewable change.

Follow these defaults unless Kentaro explicitly requests a different scope.

### PR descriptions and vault records

When a connected Obsidian vault is accessible, mirror the PR's agenda, completion state, commits, validation, and follow-up in its vault progress record. Otherwise, use the PR description as the record and follow the same PR and commit rules.

- **Context and branches.** Explain the concrete problem and resulting behavior so a reviewer can understand it without the conversation. Name the source and target branches. When keeping a vault record, also include the PR title, URL or number, current status, and the coding agent's prompt or goal with secrets omitted. Update the goal if the scope changes.
- **Agenda and completion.** Combine intended changes and acceptance checks in a checklist. Check implemented or verified items with a short explanation and relevant commit or file references. Leave pending browser and integration checks, blockers, and deferred work unchecked. Track implementation and verification separately.
- **Commits.** List short hashes and meaningful summaries of the reviewable steps.
- **Validation.** List the exact commands run and their outcomes. Include test counts, meaningful warnings, manual verification, and any pending checks. Judge completion by the required verification and report only checks that ran.
- **Limits, risks, and follow-up.** Record verification limits, material risks, scope boundaries, and concrete next steps. Identify which decisions came from Kentaro and which are assistant proposals. Track merge, deployment, and production verification separately.
- **Focus.** Describe the final implementation. Keep conversational history, abandoned design directions, and unsupported claims out of the description.
