import type { Piece } from "../chess";

// Each piece shares the same plinth and a 48-unit drawing grid.
const shapes = {
  p: <path d="M12 39Q12 34 17 31Q20 28 20 23A8 8 0 1 1 28 23Q28 28 31 31Q36 34 36 39Z" />,
  r: <>
    <path d="M9 7H16V13H21V7H27V13H32V7H39V18L34 22L35 34L39 39H9L13 34L14 22L9 18Z" />
    <path className="detail" d="M11 18H37M15 22H33M14 34H34" />
  </>,
  b: <>
    <circle cx="24" cy="6" r="3.2" />
    <path d="M11 39Q18 34 17 30C7 23 15 15 24 8C33 15 41 23 31 30Q30 34 37 39Z" />
    <path className="detail" d="M31 15L22 24M17 30H31M17 34H31" />
  </>,
  n: <>
    <path d="M11 39C11 33 23 30 23 21L12 28Q8 29 6 23L14 12L19 10L18 4L26 8L30 5L31 10Q41 16 38 39Z" />
    <path className="detail" d="M26 13Q35 18 33 33M23 21L25 18M10 23L11 22" />
    <circle cx="17.5" cy="16.5" r="1.8" fill="#20231f" stroke="none" />
  </>,
  q: <>
    <path d="M12 39L13 32L5 14L16 23L14 10L22 21L24 6L26 21L34 10L32 23L43 14L35 32L36 39Z" />
    {[[5,14],[14,10],[24,6],[34,10],[43,14]].map(([cx,cy]) => <circle key={cx} cx={cx} cy={cy} r="2.6" />)}
    <path className="detail" d="M13 31Q24 27 35 31M14 35Q24 32 34 35" />
  </>,
  k: <>
    <path d="M24 3V14M19 7H29" fill="none" strokeWidth="3.4" />
    <path d="M12 39L13 31C-1 16 12 9 19 17Q24 6 29 17C36 9 49 16 35 31L36 39Z" />
    <path className="detail" d="M19 17Q24 22 24 28Q24 22 29 17M13 31Q24 26 35 31M14 35Q24 31 34 35" />
  </>,
};

export function PieceIcon({ color, type }: Piece) {
  const edge = type === "p" ? 10 : 7;
  return <svg className={`piece piece-${color}`} viewBox="0 0 48 48" aria-hidden="true"
    stroke="#20231f" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round">
    {shapes[type]}
    <path d={`M${edge} 43V41Q${edge} 38 ${edge + 4} 38H${44 - edge}Q${48 - edge} 38 ${48 - edge} 41V43Z`} />
  </svg>;
}
