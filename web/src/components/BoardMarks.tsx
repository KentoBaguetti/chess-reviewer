import type { Square } from "../chess";

export interface Mark { from: Square; to: Square }

export function BoardMarks({ marks, squares }: { marks: Mark[]; squares: Square[] }) {
  function center(square: Square) {
    const index = squares.indexOf(square);
    return [(index % 8) + .5, Math.floor(index / 8) + .5];
  }

  return <svg className="board-marks" viewBox="0 0 8 8" aria-hidden="true">
    {marks.map(({ from, to }) => {
      const [x, y] = center(from);
      const [endX, endY] = center(to);
      const dx = endX - x, dy = endY - y;
      const length = Math.hypot(dx, dy);
      if (!length) return null;
      return <g key={from + to} transform={`translate(${x} ${y}) rotate(${Math.atan2(dy, dx) * 180 / Math.PI})`}>
        <path d={`M0 -.085 H${length - .42} V-.24 L${length} 0 L${length - .42} .24 V.085 H0 Z`} />
      </g>;
    })}
  </svg>;
}
