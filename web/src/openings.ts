import type { Color } from "./models";

export interface OpeningLine {
  id: string;
  name: string;
  moves: [uci: string, san: string][];
  hints: string[];
  plan: string;
}

export interface Opening {
  id: string;
  name: string;
  color: Color;
  description: string;
  lines: OpeningLine[];
}

export const openings: Opening[] = [
  {
    id: "london", name: "London System", color: "white",
    description: "Develop the dark-squared bishop before building a solid center.",
    lines: [
      {
        id: "early-c5", name: "Against an early …c5",
        moves: [["d2d4", "d4"], ["d7d5", "d5"], ["c1f4", "Bf4"], ["g8f6", "Nf6"], ["e2e3", "e3"],
          ["c7c5", "c5"], ["c2c3", "c3"], ["b8c6", "Nc6"], ["b1d2", "Nd2"], ["e7e6", "e6"], ["g1f3", "Ngf3"]],
        hints: [
          "Claim central space with the queen’s pawn.",
          "Bring the queen’s bishop outside the future pawn chain.",
          "Reinforce d4 and open the diagonal for your other bishop.",
          "Add a pawn defender to d4 now that Black has challenged it.",
          "Develop the queenside knight behind the c3 pawn and support a later e4 push.",
          "Bring the kingside knight out toward the center and make room to castle.",
        ],
        plan: "Finish developing and castle. Watch for pressure on d4 and b2 before committing to a kingside attack.",
      },
      {
        id: "indian-setup", name: "Against the Indian setup",
        moves: [["d2d4", "d4"], ["g8f6", "Nf6"], ["c1f4", "Bf4"], ["g7g6", "g6"], ["g1f3", "Nf3"],
          ["f8g7", "Bg7"], ["e2e3", "e3"], ["d7d6", "d6"], ["f1e2", "Be2"], ["e8g8", "O-O"], ["e1g1", "O-O"]],
        hints: [
          "Claim central space with the queen’s pawn.",
          "Develop the queen’s bishop while its path is open.",
          "Develop the kingside knight and support d4.",
          "Support d4 with a pawn and free your light-squared bishop.",
          "Use the quieter bishop development to e2 and prepare to castle.",
          "With the bishop and knight developed, bring your king to safety.",
        ],
        plan: "Develop the queenside knight and keep an eye on Black’s central breaks …e5 and …c5.",
      },
    ],
  },
  {
    id: "queens-gambit", name: "Queen’s Gambit", color: "white",
    description: "Challenge Black’s d5 pawn with c4 and learn what to do if Black takes or holds the center.",
    lines: [
      {
        id: "accepted", name: "Accepted",
        moves: [["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["d5c4", "dxc4"], ["g1f3", "Nf3"],
          ["g8f6", "Nf6"], ["e2e3", "e3"], ["c7c5", "c5"], ["f1c4", "Bxc4"], ["e7e6", "e6"], ["e1g1", "O-O"]],
        hints: [
          "Claim central space with the queen’s pawn.",
          "Challenge Black’s d5 pawn from the flank.",
          "Develop the kingside knight and reinforce your d4 pawn before recovering the pawn on c4.",
          "Open the light-squared bishop’s diagonal toward c4.",
          "Recover the pawn on c4 while developing the bishop.",
          "Castle now that your kingside bishop and knight are out.",
        ],
        plan: "Develop your queenside pieces and watch for exchanges on d4. If your d-pawn becomes isolated, use your active pieces to support it or advance it.",
      },
      {
        id: "declined", name: "Declined · Orthodox setup",
        moves: [["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["e7e6", "e6"], ["b1c3", "Nc3"],
          ["g8f6", "Nf6"], ["c1g5", "Bg5"], ["f8e7", "Be7"], ["e2e3", "e3"], ["e8g8", "O-O"], ["g1f3", "Nf3"]],
        hints: [
          "Claim central space with the queen’s pawn.",
          "Challenge Black’s d5 pawn from the flank.",
          "Develop the queenside knight to add pressure on d5.",
          "Bring out the dark-squared bishop and pin the knight to the queen before you play e3.",
          "Reinforce d4 and free your light-squared bishop.",
          "Develop the kingside knight to support d4 and get closer to castling.",
        ],
        plan: "Develop the light-squared bishop and castle. Keep pressure on d5 and be ready for Black’s freeing break …c5.",
      },
    ],
  },
  {
    id: "caro-kann", name: "Caro-Kann Defence", color: "black",
    description: "Prepare a central challenge against 1.e4 while keeping the light-squared bishop free.",
    lines: [
      {
        id: "classical", name: "Classical Variation",
        moves: [["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["b1c3", "Nc3"],
          ["d5e4", "dxe4"], ["c3e4", "Nxe4"], ["c8f5", "Bf5"], ["e4g3", "Ng3"], ["f5g6", "Bg6"]],
        hints: [
          "Prepare a pawn-supported challenge to White’s center.",
          "Challenge e4 with the queen’s pawn, supported by c6.",
          "Trade on e4 to loosen White’s center and open the bishop’s diagonal.",
          "Develop the light-squared bishop with an attack on the knight.",
          "Keep the bishop on its active diagonal while moving it out of the knight’s attack.",
        ],
        plan: "Develop the knights and support the center with …e6. Watch for White’s h-pawn advance against the bishop on g6.",
      },
      {
        id: "advance", name: "Advance Variation",
        moves: [["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["e4e5", "e5"],
          ["c8f5", "Bf5"], ["g1f3", "Nf3"], ["e7e6", "e6"], ["f1e2", "Be2"], ["c6c5", "c5"]],
        hints: [
          "Prepare a pawn-supported challenge to White’s center.",
          "Challenge e4 with the queen’s pawn, supported by c6.",
          "Get the light-squared bishop outside the pawn chain before closing its diagonal.",
          "Support d5 and open a route for the kingside bishop.",
          "Attack d4, the base of White’s pawn chain, with your c-pawn.",
        ],
        plan: "Put pressure on d4 rather than attacking the e5 pawn head-on. Develop your queenside knight to support the break.",
      },
    ],
  },
  {
    id: "sicilian", name: "Sicilian Defence", color: "black",
    description: "Challenge White’s center from the flank and learn two different setups.",
    lines: [
      {
        id: "najdorf", name: "Open Sicilian · Najdorf",
        moves: [["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["d7d6", "d6"], ["d2d4", "d4"],
          ["c5d4", "cxd4"], ["f3d4", "Nxd4"], ["g8f6", "Nf6"], ["b1c3", "Nc3"], ["a7a6", "a6"]],
        hints: [
          "Use a flank pawn to control d4.",
          "Support the e5 square without committing your e-pawn yet.",
          "Exchange your c-pawn for White’s central d-pawn.",
          "Develop the kingside knight with pressure on e4.",
          "Take away b5 from White’s pieces and prepare queenside expansion.",
        ],
        plan: "Look for queenside play with …b5 when it is safe. Choose between …e6 and …e5 based on White’s setup.",
      },
      {
        id: "closed", name: "Closed Sicilian",
        moves: [["e2e4", "e4"], ["c7c5", "c5"], ["b1c3", "Nc3"], ["b8c6", "Nc6"], ["g2g3", "g3"],
          ["g7g6", "g6"], ["f1g2", "Bg2"], ["f8g7", "Bg7"], ["d2d3", "d3"], ["d7d6", "d6"]],
        hints: [
          "Use a flank pawn to control d4.",
          "Develop the queenside knight and put more pressure on d4.",
          "Make room for your kingside bishop on the long diagonal.",
          "Place the kingside bishop on the long diagonal toward the queenside.",
          "Support c5 and open the diagonal for your other bishop.",
        ],
        plan: "Finish kingside development and castle. Look for queenside expansion while watching for White’s f-pawn advance.",
      },
    ],
  },
];
