import type { ScorePoint } from "./models";

// All scores are White-relative. A terminal mate is encoded as zero for
// either winner so the result, not the sign, distinguishes them.
export function whiteShare(point: ScorePoint): number | null {
  if (point.mate !== null) {
    if (point.mate !== 0) return point.mate > 0 ? 1 : 0;
    return point.expectedScore === 1 || point.expectedScore === 0 ? point.expectedScore : null;
  }
  // Keep small changes visible without letting a large advantage swamp the chart.
  if (point.centipawns !== null) return (1 + Math.tanh(point.centipawns / 400)) / 2;
  return point.expectedScore;
}

export function scoreLabel(point: ScorePoint): string {
  if (point.mate === 0) {
    const winner = whiteShare(point);
    return winner === null ? "Checkmate" : `${winner === 1 ? "White" : "Black"} wins by checkmate`;
  }
  if (point.mate !== null) return `${point.mate > 0 ? "White" : "Black"} mate in ${Math.abs(point.mate)}`;
  if (point.centipawns !== null) return (point.centipawns > 0 ? "+" : "") + (point.centipawns / 100).toFixed(2);
  if (point.expectedScore !== null) return `${Math.round(point.expectedScore * 100)}% expected score`;
  return "Score unavailable";
}

export function barLabel(point: ScorePoint): string {
  if (point.mate === 0) return "#";
  if (point.mate !== null) return `${point.mate < 0 ? "-" : "+"}M${Math.abs(point.mate)}`;
  if (point.centipawns !== null) {
    // Keep the narrow rail legible. The selector retains the full score.
    if (Math.abs(point.centipawns) >= 1000) {
      return (point.centipawns > 0 ? "+" : "") + (point.centipawns / 100).toFixed(Math.abs(point.centipawns) < 9995 ? 1 : 0);
    }
    return scoreLabel(point);
  }
  return point.expectedScore === null ? "—" : `${Math.round(point.expectedScore * 100)}%`;
}
