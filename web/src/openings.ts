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

// Shared ideas recur across branches. Each line has one hint per move by the learner.
const londonSetup = [
  "Claim central space with the queen’s pawn.",
  "Bring the queen’s bishop outside the future pawn chain.",
  "Reinforce d4 and open the diagonal for your other bishop.",
];
const queensGambit = [
  "Claim central space with the queen’s pawn.",
  "Challenge Black’s d5 pawn from the flank.",
];
const caroKann = [
  "Prepare a pawn-supported challenge to White’s center.",
  "Challenge e4 with the queen’s pawn, supported by c6.",
];
const sicilian = [
  "Use a flank pawn to control d4.",
];
const openSicilian = [
  ...sicilian,
  "Support the e5 square without committing your e-pawn yet.",
  "Exchange your c-pawn for White’s central d-pawn.",
  "Develop the kingside knight with pressure on e4.",
];

export const openings: Opening[] = [
  {
    id: "london", name: "London System", color: "white",
    description: "Develop the dark-squared bishop before building a solid center.",
    lines: [
      {
        id: "early-c5", name: "Against an early …c5",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c1f4", "Bf4"], ["g8f6", "Nf6"], ["e2e3", "e3"], ["c7c5", "c5"],
          ["c2c3", "c3"], ["b8c6", "Nc6"], ["b1d2", "Nd2"], ["e7e6", "e6"], ["g1f3", "Ngf3"],
        ],
        hints: [
          ...londonSetup,
          "Add a pawn defender to d4 now that Black has challenged it.",
          "Develop the queenside knight behind the c3 pawn and support a later e4 push.",
          "Bring the kingside knight out toward the center and make room to castle.",
        ],
        plan: "Finish developing and castle. Watch for pressure on d4 and b2 before committing to a kingside attack.",
      },
      {
        id: "indian-setup", name: "Against the Indian setup",
        moves: [
          ["d2d4", "d4"], ["g8f6", "Nf6"], ["c1f4", "Bf4"], ["g7g6", "g6"], ["g1f3", "Nf3"], ["f8g7", "Bg7"],
          ["e2e3", "e3"], ["d7d6", "d6"], ["f1e2", "Be2"], ["e8g8", "O-O"], ["e1g1", "O-O"],
        ],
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
      {
        id: "mirror", name: "Against a mirrored bishop",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c1f4", "Bf4"], ["g8f6", "Nf6"], ["e2e3", "e3"], ["c8f5", "Bf5"],
          ["c2c4", "c4"], ["e7e6", "e6"], ["b1c3", "Nc3"], ["c7c6", "c6"], ["d1b3", "Qb3"],
        ],
        hints: [
          ...londonSetup,
          "Break the symmetry by challenging d5 with your c-pawn.",
          "Develop the queenside knight toward d5 while Black builds a pawn triangle.",
          "Point your queen at b7, which Black’s light-squared bishop left behind.",
        ],
        plan: "If Black defends b7 with …Qb6, check what a queen trade would do to both pawn structures. Develop your kingside before committing the queen to a pawn raid.",
      },
      {
        id: "queen-pressure", name: "Defending b2 against …Qb6",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c1f4", "Bf4"], ["g8f6", "Nf6"], ["e2e3", "e3"], ["c7c5", "c5"],
          ["c2c3", "c3"], ["b8c6", "Nc6"], ["b1d2", "Nd2"], ["d8b6", "Qb6"], ["d1b3", "Qb3"],
        ],
        hints: [
          ...londonSetup,
          "Add a pawn defender to d4 now that Black has challenged it.",
          "Develop the queenside knight behind the c3 pawn and support a later e4 push.",
          "Defend b2 and offer a queen trade that would open the a-file.",
        ],
        plan: "A queen trade on b3 opens the a-file for your rook. If Black pushes …c4 instead, find a safe retreat for the queen before resuming development.",
      },
      {
        id: "bishop-trade", name: "Meeting …Bd6",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c1f4", "Bf4"], ["g8f6", "Nf6"], ["e2e3", "e3"], ["e7e6", "e6"],
          ["g1f3", "Nf3"], ["f8d6", "Bd6"], ["f4g3", "Bg3"], ["e8g8", "O-O"], ["f1d3", "Bd3"],
        ],
        hints: [
          ...londonSetup,
          "Develop the kingside knight and add another defender to d4.",
          "Retreat along the diagonal so an exchange leaves your h-pawn ready to recapture.",
          "Put the light-squared bishop on the diagonal toward h7.",
        ],
        plan: "If Black takes on g3, recapturing with the h-pawn opens a file for your rook. Consider Ne5 and decide where your king will be safest.",
      },
      {
        id: "benoni", name: "Meeting the Benoni setup",
        moves: [
          ["d2d4", "d4"], ["g8f6", "Nf6"], ["c1f4", "Bf4"], ["c7c5", "c5"], ["d4d5", "d5"], ["d7d6", "d6"],
          ["b1c3", "Nc3"], ["g7g6", "g6"], ["e2e4", "e4"], ["f8g7", "Bg7"], ["d1d2", "Qd2"],
        ],
        hints: [
          "Claim central space with the queen’s pawn.",
          "Develop the queen’s bishop while its path is open.",
          "Gain space by pushing past the attack on d4.",
          "Bring the queenside knight toward the center to prepare a broad pawn front.",
          "Occupy e4 with the support of your knight.",
          "Connect the queen to the bishop on f4 and clear d1 for possible long castling.",
        ],
        plan: "Black’s bishop on g7 looks toward b2. Watch for …b5 and consider Bh6 to trade the defender of Black’s king.",
      },
      {
        id: "knight-first", name: "Knight first · meeting …Bd6",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["g1f3", "Nf3"], ["g8f6", "Nf6"], ["c1f4", "Bf4"], ["c7c5", "c5"],
          ["e2e3", "e3"], ["b8c6", "Nc6"], ["b1d2", "Nbd2"], ["e7e6", "e6"], ["c2c3", "c3"], ["f8d6", "Bd6"],
          ["f4g3", "Bg3"],
        ],
        hints: [
          "Claim central space with the queen’s pawn.",
          "Develop the kingside knight to support the pawn on d4.",
          "Get the queen’s bishop outside the future pawn chain.",
          "Reinforce d4 while freeing the light-squared bishop.",
          "Send the queenside knight to d2, keeping c3 available for a pawn.",
          "Build the London triangle with a pawn on c3.",
          "Keep the bishop on its diagonal and invite a trade that opens the h-file.",
        ],
        plan: "The same position can arise by playing Bf4 before Nf3. Prepare Bd3 and Ne5. If Black takes on g3, compare the two pawn recaptures.",
      },
    ],
  },
  {
    id: "queens-gambit", name: "Queen’s Gambit", color: "white",
    description: "Challenge Black’s d5 pawn with c4 and learn what to do if Black takes or holds the center.",
    lines: [
      {
        id: "accepted", name: "Accepted",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["d5c4", "dxc4"], ["g1f3", "Nf3"], ["g8f6", "Nf6"],
          ["e2e3", "e3"], ["c7c5", "c5"], ["f1c4", "Bxc4"], ["e7e6", "e6"], ["e1g1", "O-O"],
        ],
        hints: [
          ...queensGambit,
          "Develop the kingside knight and reinforce your d4 pawn before recovering the pawn on c4.",
          "Open the light-squared bishop’s diagonal toward c4.",
          "Recover the pawn on c4 while developing the bishop.",
          "Castle now that your kingside bishop and knight are out.",
        ],
        plan: "Develop your queenside pieces and watch for exchanges on d4. If your d-pawn becomes isolated, use your active pieces to support it or advance it.",
      },
      {
        id: "declined", name: "Declined · Orthodox setup",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["e7e6", "e6"], ["b1c3", "Nc3"], ["g8f6", "Nf6"],
          ["c1g5", "Bg5"], ["f8e7", "Be7"], ["e2e3", "e3"], ["e8g8", "O-O"], ["g1f3", "Nf3"],
        ],
        hints: [
          ...queensGambit,
          "Develop the queenside knight to add pressure on d5.",
          "Bring out the dark-squared bishop and pin the knight to the queen before you play e3.",
          "Reinforce d4 and free your light-squared bishop.",
          "Develop the kingside knight to support d4 and get closer to castling.",
        ],
        plan: "Develop the light-squared bishop and castle. Keep pressure on d5 and be ready for Black’s freeing break …c5.",
      },
      {
        id: "exchange", name: "Declined · Exchange Variation",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["e7e6", "e6"], ["b1c3", "Nc3"], ["g8f6", "Nf6"],
          ["c4d5", "cxd5"], ["e6d5", "exd5"], ["c1g5", "Bg5"], ["f8e7", "Be7"], ["e2e3", "e3"], ["e8g8", "O-O"],
          ["f1d3", "Bd3"],
        ],
        hints: [
          ...queensGambit,
          "Develop the queenside knight to add pressure on d5.",
          "Resolve the pawn tension on d5 to give Black a new pawn structure.",
          "Pin the knight to the queen before closing the bishop’s diagonal.",
          "Support d4 and open a path for the light-squared bishop.",
          "Aim your bishop at h7 while clearing f1 for castling.",
        ],
        plan: "After Black plays …c6, consider a minority attack with b4 and b5 to weaken c6. Another plan is Nge2, f3 and e4 to build a central pawn majority.",
      },
      {
        id: "tartakower", name: "Declined · Tartakower Defence",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["e7e6", "e6"], ["b1c3", "Nc3"], ["g8f6", "Nf6"],
          ["c1g5", "Bg5"], ["f8e7", "Be7"], ["e2e3", "e3"], ["e8g8", "O-O"], ["g1f3", "Nf3"], ["h7h6", "h6"],
          ["g5h4", "Bh4"], ["b7b6", "b6"], ["c4d5", "cxd5"], ["f6d5", "Nxd5"], ["h4e7", "Bxe7"],
        ],
        hints: [
          ...queensGambit,
          "Develop the queenside knight to add pressure on d5.",
          "Bring out the dark-squared bishop and pin the knight to the queen before you play e3.",
          "Reinforce d4 and free your light-squared bishop.",
          "Develop the kingside knight to support d4 and get closer to castling.",
          "Keep the bishop on the diagonal toward e7 while stepping away from the h-pawn.",
          "Exchange on d5 before Black develops the bishop to b7.",
          "The knight has left f6. Trade the bishops on e7.",
        ],
        plan: "After …Qxe7 consider exchanging knights on d5. Use the c-file for your rook and watch for …c5 before deciding where to put the light-squared bishop.",
      },
      {
        id: "slav", name: "Slav Defence",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["c7c6", "c6"], ["g1f3", "Nf3"], ["g8f6", "Nf6"],
          ["b1c3", "Nc3"], ["d5c4", "dxc4"], ["a2a4", "a4"], ["c8f5", "Bf5"], ["e2e3", "e3"], ["e7e6", "e6"],
          ["f1c4", "Bxc4"],
        ],
        hints: [
          ...queensGambit,
          "Develop the kingside knight to support d4.",
          "Add pressure on d5 with the queenside knight.",
          "Stop Black from protecting the extra pawn with …b5.",
          "Open the light-squared bishop’s path to the captured pawn.",
          "Recover the pawn and develop the bishop in one move.",
        ],
        plan: "Castle and consider preparing e4. The advance of your a-pawn left b4 available to Black, so check for a bishop arriving there.",
      },
      {
        id: "semi-slav", name: "Semi-Slav Defence",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["c7c6", "c6"], ["g1f3", "Nf3"], ["g8f6", "Nf6"],
          ["b1c3", "Nc3"], ["e7e6", "e6"], ["e2e3", "e3"], ["b8d7", "Nbd7"], ["f1d3", "Bd3"], ["d5c4", "dxc4"],
          ["d3c4", "Bxc4"],
        ],
        hints: [
          ...queensGambit,
          "Develop the kingside knight to support d4.",
          "Add pressure on d5 with the queenside knight.",
          "Support d4 and clear the diagonal for your light-squared bishop.",
          "Develop the bishop toward h7 while keeping the c4 pawn protected.",
          "Take back the pawn with the piece that just developed.",
        ],
        plan: "Expect …b5 to chase the bishop. A retreat to d3 keeps pressure on h7. Castle and prepare e4 before Black plays …c5.",
      },
      {
        id: "chigorin", name: "Chigorin Defence",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["b8c6", "Nc6"], ["c4d5", "cxd5"], ["d8d5", "Qxd5"],
          ["e2e3", "e3"], ["e7e5", "e5"], ["b1c3", "Nc3"], ["f8b4", "Bb4"], ["c1d2", "Bd2"],
        ],
        hints: [
          ...queensGambit,
          "Exchange on d5 to draw Black’s queen into the center.",
          "Protect d4 and open the diagonal for your light-squared bishop.",
          "Develop the queenside knight with an attack on the queen.",
          "Break the pin by placing the dark-squared bishop between the knight and king.",
        ],
        plan: "If Black trades on c3, recapture with the bishop. Use the bishop pair in an open center and develop your kingside before chasing the queen again.",
      },
      {
        id: "albin", name: "Albin Countergambit",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["e7e5", "e5"], ["d4e5", "dxe5"], ["d5d4", "d4"],
          ["g1f3", "Nf3"], ["b8c6", "Nc6"], ["g2g3", "g3"], ["c8e6", "Be6"], ["b1d2", "Nbd2"],
        ],
        hints: [
          ...queensGambit,
          "Accept the gambit with the d-pawn, taking Black’s central e-pawn.",
          "Develop the knight that attacks the advanced pawn and defends e5.",
          "Make room to develop the light-squared bishop on the long diagonal.",
          "Develop the queenside knight where it protects c4 and can approach the advanced d-pawn.",
        ],
        plan: "Complete the fianchetto and castle. Watch for …Qd7 and queenside castling. Black’s advanced pawn can restrict your pieces, so plan its removal.",
      },
      {
        id: "tarrasch", name: "Tarrasch Defence",
        moves: [
          ["d2d4", "d4"], ["d7d5", "d5"], ["c2c4", "c4"], ["e7e6", "e6"], ["b1c3", "Nc3"], ["c7c5", "c5"],
          ["c4d5", "cxd5"], ["e6d5", "exd5"], ["g1f3", "Nf3"], ["b8c6", "Nc6"], ["g2g3", "g3"], ["g8f6", "Nf6"],
          ["f1g2", "Bg2"],
        ],
        hints: [
          ...queensGambit,
          "Develop the queenside knight to add pressure on d5.",
          "Exchange your c-pawn on d5 while Black’s c-pawn is advanced.",
          "Bring the kingside knight out to control e5 and d4.",
          "Prepare a long diagonal for your bishop against Black’s central pawns.",
          "Develop the bishop behind the knight on f3.",
        ],
        plan: "Castle and watch for a favorable exchange on c5. If Black gets an isolated d-pawn, blockade it on d4 and use the g2 bishop to attack it.",
      },
    ],
  },
  {
    id: "caro-kann", name: "Caro-Kann Defence", color: "black",
    description: "Prepare a central challenge against 1.e4 while keeping the light-squared bishop free.",
    lines: [
      {
        id: "classical", name: "Classical Variation",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["b1c3", "Nc3"], ["d5e4", "dxe4"],
          ["c3e4", "Nxe4"], ["c8f5", "Bf5"], ["e4g3", "Ng3"], ["f5g6", "Bg6"],
        ],
        hints: [
          ...caroKann,
          "Trade on e4 to loosen White’s center and open the bishop’s diagonal.",
          "Develop the light-squared bishop with an attack on the knight.",
          "Keep the bishop on its active diagonal while moving it out of the knight’s attack.",
        ],
        plan: "Develop the knights and support the center with …e6. Watch for White’s h-pawn advance against the bishop on g6.",
      },
      {
        id: "advance", name: "Advance Variation",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["e4e5", "e5"], ["c8f5", "Bf5"],
          ["g1f3", "Nf3"], ["e7e6", "e6"], ["f1e2", "Be2"], ["c6c5", "c5"],
        ],
        hints: [
          ...caroKann,
          "Get the light-squared bishop outside the pawn chain before closing its diagonal.",
          "Support d5 and open a route for the kingside bishop.",
          "Attack d4, the base of White’s pawn chain, with your c-pawn.",
        ],
        plan: "Develop the queenside knight to maintain pressure on d4. If White takes on c5, consider recovering the pawn with the bishop to bring it into play.",
      },
      {
        id: "exchange-caro", name: "Exchange Variation",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["e4d5", "exd5"], ["c6d5", "cxd5"],
          ["f1d3", "Bd3"], ["b8c6", "Nc6"], ["c2c3", "c3"], ["g8f6", "Nf6"], ["c1f4", "Bf4"], ["c8g4", "Bg4"],
        ],
        hints: [
          ...caroKann,
          "Recapture with the c-pawn to keep a foothold in the center.",
          "Put immediate pressure on d4 with the queenside knight.",
          "Develop the kingside knight to defend d5 and watch e4.",
          "Bring the light-squared bishop out with an attack on the queen.",
        ],
        plan: "After White develops a knight to block the attack, decide whether to trade on f3. Play …e6 and bring the kingside bishop out before castling.",
      },
      {
        id: "panov", name: "Panov Attack",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["e4d5", "exd5"], ["c6d5", "cxd5"],
          ["c2c4", "c4"], ["g8f6", "Nf6"], ["b1c3", "Nc3"], ["e7e6", "e6"], ["g1f3", "Nf3"], ["f8b4", "Bb4"],
        ],
        hints: [
          ...caroKann,
          "Recapture with the c-pawn to keep a foothold in the center.",
          "Add a knight defender to the pawn under attack on d5.",
          "Reinforce d5 with a pawn and open your dark-squared bishop’s diagonal.",
          "Pin the knight on c3 to White’s king.",
        ],
        plan: "Castle and challenge White’s center. After exchanges on d5 or c4, watch for an isolated white d-pawn and try to control the square in front of it.",
      },
      {
        id: "van-der-wiel", name: "Advance · Van der Wiel Attack",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["e4e5", "e5"], ["c8f5", "Bf5"],
          ["b1c3", "Nc3"], ["e7e6", "e6"], ["g2g4", "g4"], ["f5g6", "Bg6"], ["g1e2", "Nge2"], ["c6c5", "c5"],
        ],
        hints: [
          ...caroKann,
          "Get the light-squared bishop outside the pawn chain before closing its diagonal.",
          "Strengthen your d-pawn and open the kingside bishop’s diagonal.",
          "Save the attacked bishop on the diagonal toward c2.",
          "Strike at d4 while White has spent time advancing kingside pawns.",
        ],
        plan: "Develop with …Nc6 and consider …Qb6 against b2 and d4. Keep an escape square for the bishop on g6 if White advances the h-pawn.",
      },
      {
        id: "two-knights", name: "Two Knights Attack",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["b1c3", "Nc3"], ["d7d5", "d5"], ["g1f3", "Nf3"], ["c8g4", "Bg4"],
          ["h2h3", "h3"], ["g4f3", "Bxf3"], ["d1f3", "Qxf3"], ["e7e6", "e6"],
        ],
        hints: [
          "Prepare a pawn-supported challenge to White’s center.",
          "Challenge White’s e4 pawn before the d-pawn advances.",
          "Develop the bishop to pin White’s kingside knight to the queen.",
          "Exchange the attacked bishop for the knight on f3.",
          "Support the d-pawn and free your remaining bishop.",
        ],
        plan: "White has both bishops. Keep your central pawns connected, develop with …Nf6 and watch for a queen attack on f7.",
      },
      {
        id: "fantasy", name: "Fantasy Variation",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["f2f3", "f3"], ["d5e4", "dxe4"],
          ["f3e4", "fxe4"], ["e7e5", "e5"], ["g1f3", "Nf3"], ["c8g4", "Bg4"],
        ],
        hints: [
          ...caroKann,
          "Exchange on e4 to draw the f-pawn away from the king.",
          "Challenge the exposed center immediately with your e-pawn.",
          "Pin the knight to the queen and increase the pressure on d4.",
        ],
        plan: "The diagonal from h4 to e1 is open. Look for tactical chances there while developing your knights and keeping an eye on White’s central pawn duo.",
      },
      {
        id: "kings-indian", name: "King’s Indian Attack",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d3", "d3"], ["d7d5", "d5"], ["b1d2", "Nd2"], ["e7e5", "e5"],
          ["g1f3", "Ngf3"], ["f8d6", "Bd6"], ["g2g3", "g3"], ["g8f6", "Nf6"], ["f1g2", "Bg2"], ["e8g8", "O-O"],
        ],
        hints: [
          "Prepare a pawn-supported challenge to White’s center.",
          "Take central space with the queen’s pawn against White’s quiet setup.",
          "Claim a second central square now that White has played d3.",
          "Protect e5 with the bishop that needs to move for castling.",
          "Develop the kingside knight to support d5.",
          "Put your king behind the kingside pawns and activate the rook.",
        ],
        plan: "Use the extra central space to finish development. Decide whether to close the center with …d4 or keep the tension and prepare …Re8.",
      },
      {
        id: "immediate-c5", name: "Advance · Immediate …c5",
        moves: [
          ["e2e4", "e4"], ["c7c6", "c6"], ["d2d4", "d4"], ["d7d5", "d5"], ["e4e5", "e5"], ["c6c5", "c5"],
          ["d4c5", "dxc5"], ["e7e6", "e6"], ["c1e3", "Be3"], ["b8d7", "Nd7"],
        ],
        hints: [
          ...caroKann,
          "Attack the base of the pawn chain before developing the light-squared bishop.",
          "Open the dark-squared bishop’s path to the pawn on c5.",
          "Bring the queenside knight to d7 to attack both c5 and e5.",
        ],
        plan: "Compare recapturing on c5 with the knight or bishop. Watch the e5 pawn and plan a route for the kingside knight through e7.",
      },
    ],
  },
  {
    id: "sicilian", name: "Sicilian Defence", color: "black",
    description: "Challenge White’s center from the flank and choose a setup against open and closed positions.",
    lines: [
      {
        id: "najdorf", name: "Open Sicilian · Najdorf",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["d7d6", "d6"], ["d2d4", "d4"], ["c5d4", "cxd4"],
          ["f3d4", "Nxd4"], ["g8f6", "Nf6"], ["b1c3", "Nc3"], ["a7a6", "a6"],
        ],
        hints: [
          ...openSicilian,
          "Take away b5 from White’s pieces and prepare queenside expansion.",
        ],
        plan: "Look for queenside play with …b5 when it is safe. Choose between …e6 and …e5 based on White’s setup.",
      },
      {
        id: "closed", name: "Closed Sicilian",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["b1c3", "Nc3"], ["b8c6", "Nc6"], ["g2g3", "g3"], ["g7g6", "g6"],
          ["f1g2", "Bg2"], ["f8g7", "Bg7"], ["d2d3", "d3"], ["d7d6", "d6"],
        ],
        hints: [
          ...sicilian,
          "Develop the queenside knight and put more pressure on d4.",
          "Make room for your kingside bishop on the long diagonal.",
          "Place the kingside bishop on the long diagonal toward the queenside.",
          "Support c5 and open the diagonal for your other bishop.",
        ],
        plan: "Finish kingside development and castle. Look for queenside expansion while watching for White’s f-pawn advance.",
      },
      {
        id: "dragon", name: "Open Sicilian · Dragon",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["d7d6", "d6"], ["d2d4", "d4"], ["c5d4", "cxd4"],
          ["f3d4", "Nxd4"], ["g8f6", "Nf6"], ["b1c3", "Nc3"], ["g7g6", "g6"], ["c1e3", "Be3"], ["f8g7", "Bg7"],
          ["f2f3", "f3"], ["e8g8", "O-O"],
        ],
        hints: [
          ...openSicilian,
          "Make room for your bishop on the long diagonal toward b2.",
          "Place the dark-squared bishop behind your knight.",
          "Castle before White finishes preparing a kingside pawn attack.",
        ],
        plan: "Develop with …Nc6 and watch for a chance to play …d5. If White castles long, a rook on c8 can support pressure down the half-open file.",
      },
      {
        id: "classical-sicilian", name: "Open Sicilian · Classical",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["d7d6", "d6"], ["d2d4", "d4"], ["c5d4", "cxd4"],
          ["f3d4", "Nxd4"], ["g8f6", "Nf6"], ["b1c3", "Nc3"], ["b8c6", "Nc6"], ["c1g5", "Bg5"], ["e7e6", "e6"],
        ],
        hints: [
          ...openSicilian,
          "Develop the second knight with an attack on d4.",
          "Place a pawn on e6 to control d5 and free your kingside bishop.",
        ],
        plan: "Develop …Be7 to break the pin. White can castle long after Qd2, so keep the c-file in mind for your queenside rook.",
      },
      {
        id: "scheveningen", name: "Open Sicilian · Scheveningen",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["d7d6", "d6"], ["d2d4", "d4"], ["c5d4", "cxd4"],
          ["f3d4", "Nxd4"], ["g8f6", "Nf6"], ["b1c3", "Nc3"], ["e7e6", "e6"], ["f1e2", "Be2"], ["f8e7", "Be7"],
          ["e1g1", "O-O"], ["e8g8", "O-O"],
        ],
        hints: [
          ...openSicilian,
          "Build a compact pawn center that controls d5 and f5.",
          "Develop the dark-squared bishop one square to prepare castling.",
          "Bring your king to safety before starting queenside play.",
        ],
        plan: "Look for …a6, …Qc7 and queenside development. The …d5 break can free your position if your pieces support it.",
      },
      {
        id: "alapin", name: "Alapin Variation",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["c2c3", "c3"], ["d7d5", "d5"], ["e4d5", "exd5"], ["d8d5", "Qxd5"],
          ["d2d4", "d4"], ["c5d4", "cxd4"], ["c3d4", "cxd4"], ["b8c6", "Nc6"], ["g1f3", "Nf3"], ["c8g4", "Bg4"],
        ],
        hints: [
          ...sicilian,
          "Attack e4 immediately while White’s c-pawn occupies the knight’s natural square.",
          "Recover the pawn with your queen while White cannot play Nc3.",
          "Exchange the flank pawn to draw White’s c-pawn into the center.",
          "Develop the queenside knight with pressure on the isolated pawn.",
          "Develop the light-squared bishop by pinning the defender of d4 to the queen.",
        ],
        plan: "Watch for Nc3 attacking your queen. Keep control of d5 to restrain White’s isolated d-pawn and complete kingside development.",
      },
      {
        id: "smith-morra", name: "Smith-Morra Gambit Accepted",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["d2d4", "d4"], ["c5d4", "cxd4"], ["c2c3", "c3"], ["d4c3", "dxc3"],
          ["b1c3", "Nxc3"], ["b8c6", "Nc6"], ["f1c4", "Bc4"], ["e7e6", "e6"], ["g1f3", "Nf3"], ["d7d6", "d6"],
        ],
        hints: [
          ...sicilian,
          "Take the central pawn with your c-pawn.",
          "Accept the gambit by capturing the pawn offered on c3.",
          "Develop the queenside knight to help control d4 and e5.",
          "Block the bishop’s route to f7 and cover d5.",
          "Secure e5 and free the light-squared bishop’s diagonal.",
        ],
        plan: "Develop your kingside quickly. Watch the open c-file and the e5 advance, and be ready to return the extra pawn if your king needs time to castle.",
      },
      {
        id: "rossolimo", name: "Rossolimo Variation",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["b8c6", "Nc6"], ["f1b5", "Bb5"], ["g7g6", "g6"],
          ["e1g1", "O-O"], ["f8g7", "Bg7"], ["f1e1", "Re1"], ["e7e5", "e5"],
        ],
        hints: [
          ...sicilian,
          "Develop the queenside knight and increase control of d4.",
          "Prepare to put the kingside bishop on the long diagonal.",
          "Develop the bishop toward the center and prepare to castle.",
          "Use the e-pawn to control d4 before White builds a broad center.",
        ],
        plan: "Develop the knight via e7 and castle. If White exchanges on c6, compare pawn recaptures and consider which open file would help your rooks.",
      },
      {
        id: "moscow", name: "Moscow Variation",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["d7d6", "d6"], ["f1b5", "Bb5+"], ["c8d7", "Bd7"],
          ["b5d7", "Bxd7+"], ["d8d7", "Qxd7"], ["e1g1", "O-O"], ["b8c6", "Nc6"],
        ],
        hints: [
          ...sicilian,
          "Support the e5 square without committing your e-pawn yet.",
          "Block the check by offering a bishop trade.",
          "Recapture with the queen so the b8 knight can still develop to c6.",
          "Develop the queenside knight toward the center and guard e5.",
        ],
        plan: "White can prepare d4 with c3. Bring the kingside knight out and decide whether the bishop belongs on g7 or e7.",
      },
      {
        id: "grand-prix", name: "Grand Prix Attack",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["b1c3", "Nc3"], ["b8c6", "Nc6"], ["f2f4", "f4"], ["g7g6", "g6"],
          ["g1f3", "Nf3"], ["f8g7", "Bg7"], ["f1c4", "Bc4"], ["e7e6", "e6"], ["e1g1", "O-O"], ["g8e7", "Nge7"],
        ],
        hints: [
          ...sicilian,
          "Develop the queenside knight to control d4.",
          "Prepare a long diagonal for your kingside bishop.",
          "Develop your bishop on the long diagonal toward b2.",
          "Block the bishop’s route to f7 and make room for a knight on e7.",
          "Develop the kingside knight behind your e-pawn, keeping the bishop’s diagonal open.",
        ],
        plan: "Castle and look for …d5 to challenge the bishop on c4. If White pushes f5, check whether the center can be opened first.",
      },
      {
        id: "taimanov", name: "Open Sicilian · Taimanov",
        moves: [
          ["e2e4", "e4"], ["c7c5", "c5"], ["g1f3", "Nf3"], ["e7e6", "e6"], ["d2d4", "d4"], ["c5d4", "cxd4"],
          ["f3d4", "Nxd4"], ["b8c6", "Nc6"], ["b1c3", "Nc3"], ["d8c7", "Qc7"], ["c1e3", "Be3"], ["a7a6", "a6"],
        ],
        hints: [
          ...sicilian,
          "Control d5 with the e-pawn and open a route for your dark-squared bishop.",
          "Trade your flank pawn for White’s central d-pawn.",
          "Develop the queenside knight with an attack on d4.",
          "Place the queen on the half-open file and add pressure along the diagonal to h2.",
          "Keep a white knight out of b5 and prepare queenside expansion.",
        ],
        plan: "Develop the kingside with …Nf6 and …Bb4 or …Be7. If White starts a kingside pawn advance, check whether …d5 works before pressing forward with …b5.",
      },
    ],
  },
];
