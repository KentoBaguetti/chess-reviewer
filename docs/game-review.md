# Game review

Import a PGN or a game from the public Chess.com archive. You can replay the moves immediately. Run Stockfish analysis to find up to five turning points and up to three strong moves.

## Review a game

Choose **Open review** on the replay screen to see highlights immediately. Select **Review full game** to start at move one or **First key moment** to jump to the earliest highlight. **Compare lines** explores the continuations. **Retry position** lets you try again without a grade.

Choose **Practice first** if you want to find the moves before seeing Stockfish’s answers. Try a move, reveal the answer or skip a position. Confirm a useful theme or add your own. Save positions you want to [practice later](practice.md).

You can switch to **View game review** with positions remaining, then return with **Practice positions**. Viewing the game leaves those positions and your grades unchanged. **Finish review** records completion once all positions are addressed. Games without turning points go straight to the summary.

To play beyond the suggested line, start a game against Stockfish from a replay or practice position. You can save the resulting game and analyze it too.

## Explore a position

In guided review, choose **Explore position** to play either side without recording an attempt. At a highlighted decision you start just before the highlighted move. On other moves you start from the displayed position, except at the end of the game.

Stockfish compares your move with its recommendation from the same position. Both percentages are expected scores for the side that just moved, counting a draw as half a point. A fresh search can differ from the saved analysis. Each search starts from the current board and does not include earlier repetitions.

Play the suggested reply, try the recommendation instead, or make another move on the board. Select an earlier move to discard the rest of the line. **Undo move** takes back one move. **Reset position** starts over. **Return to game** discards the variation and restores the selected game move.

## Read the summary

**Moves within tolerance** counts eligible moves that lost at most three percentage points of expected score. Forced moves with only one legal option and moves without reliable scores are excluded. Missing or allowing a forced mate falls outside tolerance.

## Guided review shortcuts

| Key | Action |
| --- | --- |
| ← / → | Step through moves |
| Shift + ← / → | Jump between key moments |
| Home / End | Go to the first or last position |
| Escape | Return to the summary |

## Board controls

Click or drag a piece to see legal moves. Dots show open destinations and rings show captures. Scheduled practice hides these hints until you enter a retry. Replay and guided opening lessons show all legal moves. Opening recall, random opponents and daily opening reviews hide the markers.

Right-click a square to mark it red or drag with the right button to draw an orange arrow. Repeat the same gesture to remove one mark. Left-click the board or press Escape to clear them all. Marks follow the board when you flip it and clear when the position changes.
