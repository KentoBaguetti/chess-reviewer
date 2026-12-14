# Themes, weaknesses, and daily practice

Start with a [game review](game-review.md), then open **Progress → Weakness profile** to see which mistakes recur. **Learning → Practice → Today’s plan** gives you positions to work on.

## How moves get labels

After you try a move or reveal the answer, Chess Lab labels your original game decision. It compares the stored Stockfish lines for the move you played and the engine recommendation. The rules run locally and also work on previously analyzed games. No language model is required.

Expected score is the chance of a win plus half the chance of a draw. A drop from 70% to 50% costs 20 percentage points and counts as a mistake.

| Expected score lost at a turning point | Severity |
| --- | --- |
| Under 15 percentage points | Inaccuracy |
| 15 to under 30 points | Mistake |
| 30 points or more | Blunder |

Allowing forced mate also counts as a blunder. A **miss** records a missed forced mate or material opportunity. It can occur at any severity, so one position can be both a miss and a blunder.

The app checks up to six half-moves for captures, material losses, exchanges, forks, absolute pins, skewers, discovered attacks and back-rank mates. Short lines can overlook compensation or longer combinations. Confirm a suggested theme or save your own to override the suggestions. The Rapid report uses confirmed themes from completed reviews.

## When a weakness counts as recurring

The profile compares your latest 20 analyzed games across time controls with the previous 20. Each game contributes up to five verified turning points. Skipped positions and those marked unhelpful are excluded.

A theme ranks as recurring when it appears in **at least two different games**. Three missed forks in one game count as one game for recurrence. Miss and blunder totals count individual positions, which can appear under multiple themes.

Recurring themes rank first. Within each group, the ranking takes into account how recently and often the theme appeared, the total expected score lost, and how often you failed the first try in scheduled practice.

## What to practice today

**Scheduled reviews** start the day after you save a position. Successful reviews earn intervals of 1, 3, 7 and 14 days. An unsuccessful review resets the interval and brings the position back tomorrow.

**Today’s plan** adds up to eight distinct positions. Four slots target the top theme, two target the second, and the rest use a mix. The planner favors older or unpracticed positions, then fewer scheduled attempts and larger losses. It excludes positions due for review or already graded on schedule today.

Extra attempts and reveals count toward matching daily positions without changing scheduled accuracy. Skips and ungraded attempts leave positions available. Reopen the plan to refresh it. The day follows your configured practice time zone.

[Opening training](opening-training.md) has its own daily set and review schedule.
