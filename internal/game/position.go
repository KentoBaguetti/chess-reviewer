package game

import (
	"fmt"
	"strconv"
	"strings"
)

const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

const (
	whiteKingSide uint8 = 1 << iota
	whiteQueenSide
	blackKingSide
	blackQueenSide
)

type Position struct {
	board    [64]byte
	black    bool
	castling uint8
	target   int
	halfmove int
	fullmove int
}

type boardMove struct {
	from, to int
	promote  byte
}

type direction struct{ file, rank int }

var diagonal = []direction{{1, 1}, {-1, -1}, {-1, 1}, {1, -1}}
var straight = []direction{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
var kingDirections = append(append([]direction{}, diagonal...), straight...)
var knightDirections = []direction{{1, 2}, {2, 1}, {-1, 2}, {-2, 1}, {1, -2}, {2, -1}, {-1, -2}, {-2, -1}}

func ParseFEN(fen string) (Position, error) {
	position := Position{target: -1}
	fields := strings.Fields(fen)
	if len(fields) != 6 {
		return position, fmt.Errorf("FEN must have six fields")
	}
	ranks := strings.Split(fields[0], "/")
	if len(ranks) != 8 {
		return position, fmt.Errorf("FEN must have eight ranks")
	}
	var kings [2]int
	for row, rank := range ranks {
		file := 0
		for _, piece := range []byte(rank) {
			if piece >= '1' && piece <= '8' {
				file += int(piece - '0')
				continue
			}
			if !strings.ContainsRune("PNBRQKpnbrqk", rune(piece)) || file >= 8 {
				return position, fmt.Errorf("invalid FEN board")
			}
			if kind(piece) == 'P' && (row == 0 || row == 7) {
				return position, fmt.Errorf("FEN has a pawn on a promotion rank")
			}
			switch piece {
			case 'K':
				kings[0]++
			case 'k':
				kings[1]++
			}
			position.board[(7-row)*8+file] = piece
			file++
		}
		if file != 8 {
			return position, fmt.Errorf("FEN rank %d must have eight squares", 8-row)
		}
	}
	if kings != [2]int{1, 1} {
		return position, fmt.Errorf("FEN must contain one king per side")
	}
	switch fields[1] {
	case "w":
	case "b":
		position.black = true
	default:
		return position, fmt.Errorf("invalid FEN side to move")
	}
	if fields[2] != "-" {
		for _, letter := range []byte(fields[2]) {
			index := strings.IndexByte("KQkq", letter)
			if index < 0 || position.castling&(1<<index) != 0 {
				return position, fmt.Errorf("invalid FEN castling rights")
			}
			position.castling |= 1 << index
		}
	}
	if fields[3] != "-" {
		target := parseSquare(fields[3])
		expectedRank := 5
		if position.black {
			expectedRank = 2
		}
		if target < 0 || target/8 != expectedRank || position.board[target] != 0 {
			return position, fmt.Errorf("invalid FEN en passant square")
		}
		position.target = target
	}
	var err error
	position.halfmove, err = strconv.Atoi(fields[4])
	if err != nil || position.halfmove < 0 {
		return position, fmt.Errorf("invalid FEN halfmove clock")
	}
	position.fullmove, err = strconv.Atoi(fields[5])
	if err != nil || position.fullmove < 1 {
		return position, fmt.Errorf("invalid FEN fullmove counter")
	}
	if position.inCheck(!position.black) {
		return position, fmt.Errorf("FEN has the side that just moved in check")
	}
	return position, nil
}

func (p Position) FEN() string {
	var board strings.Builder
	for rank := 7; rank >= 0; rank-- {
		if rank != 7 {
			board.WriteByte('/')
		}
		empty := byte(0)
		for _, piece := range p.board[rank*8 : rank*8+8] {
			if piece == 0 {
				empty++
				continue
			}
			if empty != 0 {
				board.WriteByte('0' + empty)
				empty = 0
			}
			board.WriteByte(piece)
		}
		if empty != 0 {
			board.WriteByte('0' + empty)
		}
	}
	side := "w"
	if p.black {
		side = "b"
	}
	var rights strings.Builder
	for index, letter := range []byte("KQkq") {
		if p.castling&(1<<index) != 0 {
			rights.WriteByte(letter)
		}
	}
	if rights.Len() == 0 {
		rights.WriteByte('-')
	}
	target := "-"
	if p.target >= 0 {
		target = squareName(p.target)
	}
	return fmt.Sprintf("%s %s %s %s %d %d", board.String(), side, rights.String(), target, p.halfmove, p.fullmove)
}

func (p Position) Side() string {
	if p.black {
		return "black"
	}
	return "white"
}

func (p Position) PlayUCI(uci string) (Position, error) {
	for _, move := range p.legalMoves() {
		if move.uci() == uci {
			return p.apply(move), nil
		}
	}
	return Position{}, fmt.Errorf("illegal move %q", uci)
}

func (p Position) LegalMoves() []string {
	moves := p.legalMoves()
	result := make([]string, len(moves))
	for index, move := range moves {
		result[index] = move.uci()
	}
	return result
}

// Terminal handles outcomes available from a position alone. Game history is needed for repetition.
func (p Position) Terminal() (string, bool) {
	if len(p.legalMoves()) == 0 {
		if !p.inCheck(p.black) {
			return "1/2-1/2", true
		}
		if p.black {
			return "1-0", true
		}
		return "0-1", true
	}
	if p.halfmove >= 150 || p.insufficientMaterial() {
		return "1/2-1/2", true
	}
	return "*", false
}

// RepetitionKey includes the en passant square only if a capture is legal.
func (p Position) RepetitionKey() string {
	if p.target >= 0 {
		target := p.target
		p.target = -1
		candidate := p
		candidate.target = target
		for _, move := range candidate.legalMoves() {
			if move.to == target && kind(candidate.board[move.from]) == 'P' && move.from%8 != target%8 {
				p.target = target
				break
			}
		}
	}
	return strings.Join(strings.Fields(p.FEN())[:4], " ")
}

// PieceAt returns the FEN piece letter at a square, or zero for an empty or invalid square.
func (p Position) PieceAt(square string) byte {
	index := parseSquare(square)
	if index < 0 {
		return 0
	}
	return p.board[index]
}

func (p Position) insufficientMaterial() bool {
	knights, bishops := 0, 0
	bishopColor := -1
	for square, piece := range p.board {
		switch kind(piece) {
		case 'N':
			knights++
		case 'B':
			bishops++
			color := (square/8 + square%8) % 2
			if bishopColor != -1 && color != bishopColor {
				return false
			}
			bishopColor = color
		case 0, 'K':
		default:
			return false
		}
	}
	return knights+bishops <= 1 || knights == 0
}

func (p Position) legalMoves() []boardMove {
	moves := make([]boardMove, 0, 48)
	for square, piece := range p.board {
		if piece == 0 || isBlack(piece) != p.black {
			continue
		}
		switch kind(piece) {
		case 'P':
			moves = p.pawnMoves(moves, square)
		case 'N':
			moves = p.directionMoves(moves, square, knightDirections, false)
		case 'B':
			moves = p.directionMoves(moves, square, diagonal, true)
		case 'R':
			moves = p.directionMoves(moves, square, straight, true)
		case 'Q':
			moves = p.directionMoves(moves, square, kingDirections, true)
		case 'K':
			moves = p.directionMoves(moves, square, kingDirections, false)
			moves = p.castleMoves(moves, square)
		}
	}
	legal := moves[:0]
	for _, move := range moves {
		next := p.apply(move)
		if !next.inCheck(p.black) {
			legal = append(legal, move)
		}
	}
	return legal
}

func (p Position) pawnMoves(moves []boardMove, from int) []boardMove {
	step, initial, promotion := 1, 1, 7
	if p.black {
		step, initial, promotion = -1, 6, 0
	}
	rank := from/8 + step
	if rank < 0 || rank >= 8 {
		return moves
	}
	forward := rank*8 + from%8
	if p.board[forward] == 0 {
		moves = appendPawnMove(moves, from, forward, promotion)
		double := forward + 8*step
		if from/8 == initial && p.board[double] == 0 {
			moves = append(moves, boardMove{from: from, to: double})
		}
	}
	for _, delta := range []int{-1, 1} {
		file := from%8 + delta
		if file < 0 || file >= 8 {
			continue
		}
		to := rank*8 + file
		target := p.board[to]
		if target != 0 && isBlack(target) != p.black && kind(target) != 'K' {
			moves = appendPawnMove(moves, from, to, promotion)
		} else if to == p.target && target == 0 && p.board[to-8*step] == colored('P', !p.black) {
			moves = append(moves, boardMove{from: from, to: to})
		}
	}
	return moves
}

func appendPawnMove(moves []boardMove, from, to, promoteRank int) []boardMove {
	if to/8 != promoteRank {
		return append(moves, boardMove{from: from, to: to})
	}
	for _, promotion := range []byte("qrbn") {
		moves = append(moves, boardMove{from: from, to: to, promote: promotion})
	}
	return moves
}

func (p Position) directionMoves(moves []boardMove, from int, directions []direction, sliding bool) []boardMove {
	for _, delta := range directions {
		for to := stepSquare(from, delta); to >= 0; to = stepSquare(to, delta) {
			piece := p.board[to]
			if piece == 0 || (isBlack(piece) != p.black && kind(piece) != 'K') {
				moves = append(moves, boardMove{from: from, to: to})
			}
			if piece != 0 || !sliding {
				break
			}
		}
	}
	return moves
}

func (p Position) castleMoves(moves []boardMove, from int) []boardMove {
	home := 4
	kingSide, queenSide := uint8(whiteKingSide), uint8(whiteQueenSide)
	if p.black {
		home, kingSide, queenSide = 60, blackKingSide, blackQueenSide
	}
	if from != home || p.castling&(kingSide|queenSide) == 0 || p.attacked(from, !p.black) {
		return moves
	}
	rook := colored('R', p.black)
	if p.castling&kingSide != 0 && p.board[from+1] == 0 && p.board[from+2] == 0 &&
		p.board[from+3] == rook && !p.attacked(from+1, !p.black) {
		moves = append(moves, boardMove{from: from, to: from + 2})
	}
	if p.castling&queenSide != 0 && p.board[from-1] == 0 && p.board[from-2] == 0 &&
		p.board[from-3] == 0 && p.board[from-4] == rook && !p.attacked(from-1, !p.black) {
		moves = append(moves, boardMove{from: from, to: from - 2})
	}
	return moves
}

func (p Position) inCheck(black bool) bool {
	king := colored('K', black)
	for square, piece := range p.board {
		if piece == king {
			return p.attacked(square, !black)
		}
	}
	return false
}

func (p Position) attacked(square int, black bool) bool {
	pawnRank := -1
	if black {
		pawnRank = 1
	}
	for _, file := range []int{-1, 1} {
		from := stepSquare(square, direction{file, pawnRank})
		if from >= 0 && p.board[from] == colored('P', black) {
			return true
		}
	}
	for _, delta := range knightDirections {
		from := stepSquare(square, delta)
		if from >= 0 && p.board[from] == colored('N', black) {
			return true
		}
	}
	for index, delta := range kingDirections {
		distance := 1
		for from := stepSquare(square, delta); from >= 0; from = stepSquare(from, delta) {
			piece := p.board[from]
			if piece == 0 {
				distance++
				continue
			}
			if isBlack(piece) == black {
				letter := kind(piece)
				if letter == 'Q' || (letter == 'K' && distance == 1) ||
					(letter == 'B' && index < len(diagonal)) || (letter == 'R' && index >= len(diagonal)) {
					return true
				}
			}
			break
		}
	}
	return false
}

func (p Position) apply(move boardMove) Position {
	piece, capture := p.board[move.from], p.board[move.to]
	step := 8
	if p.black {
		step = -8
	}
	p.board[move.from] = 0
	p.board[move.to] = piece
	oldTarget := p.target
	p.target = -1
	switch kind(piece) {
	case 'P':
		if move.to == oldTarget && capture == 0 && move.from%8 != move.to%8 {
			capture = p.board[move.to-step]
			p.board[move.to-step] = 0
		}
		if move.to-move.from == 2*step {
			p.target = move.from + step
		}
		if move.promote != 0 {
			p.board[move.to] = colored(kind(move.promote), p.black)
		}
	case 'K':
		if p.black {
			p.castling &^= blackKingSide | blackQueenSide
		} else {
			p.castling &^= whiteKingSide | whiteQueenSide
		}
		switch move.to - move.from {
		case 2:
			p.board[move.from+1], p.board[move.from+3] = p.board[move.from+3], 0
		case -2:
			p.board[move.from-1], p.board[move.from-4] = p.board[move.from-4], 0
		}
	}
	p.castling &^= rookRights(move.from) | rookRights(move.to)
	p.halfmove++
	if capture != 0 || kind(piece) == 'P' {
		p.halfmove = 0
	}
	if p.black {
		p.fullmove++
	}
	p.black = !p.black
	return p
}

func rookRights(square int) uint8 {
	switch square {
	case 0:
		return whiteQueenSide
	case 7:
		return whiteKingSide
	case 56:
		return blackQueenSide
	case 63:
		return blackKingSide
	default:
		return 0
	}
}

func stepSquare(from int, delta direction) int {
	file, rank := from%8+delta.file, from/8+delta.rank
	if file < 0 || file > 7 || rank < 0 || rank > 7 {
		return -1
	}
	return rank*8 + file
}

func parseSquare(square string) int {
	if len(square) != 2 || square[0] < 'a' || square[0] > 'h' || square[1] < '1' || square[1] > '8' {
		return -1
	}
	return int(square[1]-'1')*8 + int(square[0]-'a')
}

func squareName(square int) string {
	return string([]byte{'a' + byte(square%8), '1' + byte(square/8)})
}

func (move boardMove) uci() string {
	result := squareName(move.from) + squareName(move.to)
	if move.promote != 0 {
		result += string(move.promote)
	}
	return result
}

func kind(piece byte) byte {
	if isBlack(piece) {
		return piece - ('a' - 'A')
	}
	return piece
}

func colored(piece byte, black bool) byte {
	if black {
		return piece + ('a' - 'A')
	}
	return piece
}

func isBlack(piece byte) bool { return piece >= 'a' && piece <= 'z' }
