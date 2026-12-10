package game

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Summary struct {
	ID           string     `json:"id"`
	White        string     `json:"white"`
	Black        string     `json:"black"`
	Result       string     `json:"result"`
	PlayerColor  *string    `json:"playerColor"`
	PlayedAt     *time.Time `json:"playedAt"`
	TimeClass    *string    `json:"timeClass"`
	TimeControl  *string    `json:"timeControl"`
	Rated        *bool      `json:"rated"`
	Rating       *int       `json:"rating"`
	Source       string     `json:"source"`
	ReviewStatus string     `json:"reviewStatus"`
}

type Move struct {
	Ply int    `json:"ply"`
	UCI string `json:"uci"`
	SAN string `json:"san"`
	FEN string `json:"fen"`
}

type Game struct {
	Summary
	InitialFEN  string `json:"initialFen"`
	Moves       []Move `json:"moves"`
	PGN         string `json:"pgn"`
	SourceKey   string `json:"-"`
	Fingerprint string `json:"-"`
	DateKey     string `json:"-"`
	WhiteRating *int   `json:"-"`
	BlackRating *int   `json:"-"`
}

func (g *Game) AssignColor(color *string) {
	g.PlayerColor = color
	g.Rating = nil
	if color == nil {
		return
	}
	if *color == "white" {
		g.Rating = g.WhiteRating
	} else {
		g.Rating = g.BlackRating
	}
}

// SetTimeControl records a source's time control when it is known.
func (g *Game) SetTimeControl(value string) {
	if cleaned := strings.TrimSpace(value); cleaned != "" && cleaned != "?" {
		g.TimeControl = &cleaned
	}
}

func ParsePGN(raw string, playerColor *string) (Game, error) {
	if playerColor != nil && *playerColor != "white" && *playerColor != "black" {
		return Game{}, fmt.Errorf("player color must be white or black")
	}
	tags, tokens, err := lexPGN(strings.TrimPrefix(raw, "\uFEFF"))
	if err != nil {
		return Game{}, err
	}
	switch strings.ToLower(strings.TrimSpace(tags["Variant"])) {
	case "", "standard", "chess", "normal":
	default:
		return Game{}, fmt.Errorf("unsupported chess variant %q", tags["Variant"])
	}
	initial := tags["FEN"]
	if initial == "" {
		if tags["SetUp"] == "1" {
			return Game{}, fmt.Errorf("SetUp requires a FEN")
		}
		initial = StartFEN
	}
	position, err := ParseFEN(initial)
	if err != nil {
		return Game{}, err
	}
	initial = position.FEN()
	moves := make([]Move, 0, len(tokens))
	result := tags["Result"]
	if result != "" && !validResult(result) {
		return Game{}, fmt.Errorf("invalid PGN result %q", result)
	}
	ended := false
	var forcedResult string
	occurrences := map[string]int{position.RepetitionKey(): 1}
	if outcome, final := position.Terminal(); final {
		forcedResult = outcome
	}
	for _, token := range tokens {
		token = stripMoveNumber(token)
		if token == "" || token == "e.p." || token == "ep" {
			continue
		}
		if ended {
			return Game{}, fmt.Errorf("expected one PGN game")
		}
		if validResult(token) {
			if result != "" && result != token {
				return Game{}, fmt.Errorf("PGN result tag and movetext disagree")
			}
			result, ended = token, true
			continue
		}
		if forcedResult != "" {
			return Game{}, fmt.Errorf("PGN continues after the game ended at ply %d", len(moves))
		}
		move, san, err := position.parseSAN(token)
		if err != nil {
			return Game{}, fmt.Errorf("ply %d: %w", len(moves)+1, err)
		}
		position = position.apply(move)
		moves = append(moves, Move{Ply: len(moves) + 1, UCI: move.uci(), SAN: san, FEN: position.FEN()})
		key := position.RepetitionKey()
		occurrences[key]++
		if outcome, final := position.Terminal(); final {
			forcedResult = outcome
		} else if occurrences[key] >= 5 {
			forcedResult = "1/2-1/2"
		}
	}
	if result == "" || result == "*" {
		return Game{}, fmt.Errorf("PGN must contain a completed game result")
	}
	if forcedResult != "" && forcedResult != result {
		return Game{}, fmt.Errorf("PGN result %q disagrees with terminal position %q", result, forcedResult)
	}
	playedAt, dateKey := pgnDate(tags)
	g := Game{
		Summary: Summary{
			White:        playerName(tags["White"]),
			Black:        playerName(tags["Black"]),
			Result:       result,
			PlayedAt:     playedAt,
			Source:       "pgn",
			ReviewStatus: "unreviewed",
		},
		InitialFEN:  initial,
		Moves:       moves,
		PGN:         raw,
		DateKey:     dateKey,
		WhiteRating: pgnRating(tags["WhiteElo"]),
		BlackRating: pgnRating(tags["BlackElo"]),
	}
	g.AssignColor(playerColor)
	g.SetTimeControl(tags["TimeControl"])
	g.SourceKey = ChessComSourceKey(tags["Link"])
	if g.SourceKey == "" {
		g.SourceKey = ChessComSourceKey(tags["Site"])
	}
	g.Fingerprint = fingerprint(g)
	return g, nil
}

func ChessComSourceKey(raw string) string {
	link, err := url.Parse(raw)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") ||
		(!strings.EqualFold(link.Host, "chess.com") && !strings.EqualFold(link.Host, "www.chess.com")) {
		return ""
	}
	segments := strings.Split(strings.Trim(link.Path, "/"), "/")
	if len(segments) == 4 && segments[0] == "analysis" {
		segments = segments[1:]
	}
	if len(segments) != 3 || segments[0] != "game" || (segments[1] != "live" && segments[1] != "daily") {
		return ""
	}
	id, err := strconv.ParseUint(segments[2], 10, 64)
	if err != nil || id == 0 {
		return ""
	}
	return fmt.Sprintf("chesscom:%s:%d", segments[1], id)
}

func fingerprint(g Game) string {
	identity := []string{
		g.InitialFEN,
		strings.ToLower(strings.TrimSpace(g.White)),
		strings.ToLower(strings.TrimSpace(g.Black)),
		g.Result,
	}
	for _, move := range g.Moves {
		identity = append(identity, move.UCI)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(identity, "\x00"))))
}

func playerName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "?"
	}
	return name
}

func pgnRating(text string) *int {
	rating, err := strconv.Atoi(text)
	if err != nil || rating < 1 {
		return nil
	}
	return &rating
}

func pgnDate(tags map[string]string) (*time.Time, string) {
	date := tags["UTCDate"]
	if date != "" && tags["UTCTime"] != "" {
		instant, err := time.Parse("2006.01.02 15:04:05", date+" "+tags["UTCTime"])
		if err == nil {
			return &instant, instant.Format(time.DateOnly)
		}
	}
	if date == "" {
		date = tags["Date"]
	}
	parsed, err := time.Parse("2006.01.02", date)
	if err != nil {
		return nil, ""
	}
	return nil, parsed.Format(time.DateOnly)
}

func validResult(result string) bool {
	switch result {
	case "1-0", "0-1", "1/2-1/2", "*":
		return true
	}
	return false
}

func stripMoveNumber(token string) string {
	index := 0
	for index < len(token) && token[index] >= '0' && token[index] <= '9' {
		index++
	}
	if index == len(token) || token[index] != '.' {
		return token
	}
	return strings.TrimLeft(token[index:], ".")
}

func (p Position) parseSAN(input string) (boardMove, string, error) {
	input = strings.ReplaceAll(input, "0", "O")
	base := strings.TrimRight(input, "+#!?")
	moves := p.legalMoves()
	for _, move := range moves {
		san := p.baseSAN(move, moves)
		if san == base {
			return move, p.checkSuffix(move, san), nil
		}
	}
	return boardMove{}, "", fmt.Errorf("invalid SAN move %q", input)
}

// SAN formats a legal UCI move as standard algebraic notation in this position.
func (p Position) SAN(uci string) (string, error) {
	moves := p.legalMoves()
	for _, move := range moves {
		if move.uci() == uci {
			return p.checkSuffix(move, p.baseSAN(move, moves)), nil
		}
	}
	return "", fmt.Errorf("illegal move %q", uci)
}

// PlayMove returns a legal move with its notation and resulting position.
func (p Position) PlayMove(uci string, ply int) (Move, Position, error) {
	moves := p.legalMoves()
	for _, move := range moves {
		if move.uci() == uci {
			next := p.apply(move)
			san := p.checkSuffix(move, p.baseSAN(move, moves))
			return Move{Ply: ply, UCI: uci, SAN: san, FEN: next.FEN()}, next, nil
		}
	}
	return Move{}, Position{}, fmt.Errorf("illegal move %q", uci)
}

func (p Position) checkSuffix(move boardMove, san string) string {
	next := p.apply(move)
	if !next.inCheck(next.black) {
		return san
	}
	if len(next.legalMoves()) == 0 {
		return san + "#"
	}
	return san + "+"
}

func (p Position) baseSAN(move boardMove, moves []boardMove) string {
	piece := kind(p.board[move.from])
	if piece == 'K' {
		switch move.to - move.from {
		case 2:
			return "O-O"
		case -2:
			return "O-O-O"
		}
	}
	capture := p.board[move.to] != 0 || (piece == 'P' && move.from%8 != move.to%8)
	var san strings.Builder
	if piece == 'P' {
		if capture {
			san.WriteByte('a' + byte(move.from%8))
		}
	} else {
		san.WriteByte(piece)
		conflict, sameFile, sameRank := false, false, false
		for _, candidate := range moves {
			if candidate.to == move.to && candidate.from != move.from && kind(p.board[candidate.from]) == piece {
				conflict = true
				sameFile = sameFile || candidate.from%8 == move.from%8
				sameRank = sameRank || candidate.from/8 == move.from/8
			}
		}
		if conflict {
			if !sameFile || sameRank {
				san.WriteByte('a' + byte(move.from%8))
			}
			if sameFile {
				san.WriteByte('1' + byte(move.from/8))
			}
		}
	}
	if capture {
		san.WriteByte('x')
	}
	san.WriteString(squareName(move.to))
	if move.promote != 0 {
		san.WriteByte('=')
		san.WriteByte(kind(move.promote))
	}
	return san.String()
}

func lexPGN(text string) (map[string]string, []string, error) {
	tags := make(map[string]string)
	var tokens []string
	variation := 0
	for index := 0; index < len(text); {
		char := text[index]
		switch char {
		case ' ', '\t', '\r', '\n':
			index++
		case ';', '%':
			if char == '%' && index != 0 && text[index-1] != '\n' {
				return nil, nil, fmt.Errorf("unexpected PGN percent escape")
			}
			for index < len(text) && text[index] != '\n' {
				index++
			}
		case '{':
			end := strings.IndexByte(text[index+1:], '}')
			if end < 0 {
				return nil, nil, fmt.Errorf("unterminated PGN comment")
			}
			index += end + 2
		case '(':
			variation++
			index++
		case ')':
			if variation == 0 {
				return nil, nil, fmt.Errorf("unexpected PGN variation end")
			}
			variation--
			index++
		case '[':
			if variation != 0 || len(tokens) != 0 {
				return nil, nil, fmt.Errorf("unexpected PGN tag after movetext")
			}
			key, value, end, err := readTag(text, index+1)
			if err != nil {
				return nil, nil, err
			}
			if _, exists := tags[key]; exists {
				return nil, nil, fmt.Errorf("duplicate PGN tag %q", key)
			}
			tags[key] = value
			index = end
		case '$':
			start := index + 1
			index = start
			for index < len(text) && text[index] >= '0' && text[index] <= '9' {
				index++
			}
			if index == start {
				return nil, nil, fmt.Errorf("invalid PGN numeric annotation")
			}
		case '}', ']':
			return nil, nil, fmt.Errorf("unexpected PGN delimiter %q", char)
		default:
			start := index
			for index < len(text) && !strings.ContainsRune(" \t\r\n;%{}()[]$", rune(text[index])) {
				index++
			}
			if variation == 0 {
				tokens = append(tokens, text[start:index])
			}
		}
	}
	if variation != 0 {
		return nil, nil, fmt.Errorf("unterminated PGN variation")
	}
	return tags, tokens, nil
}

func readTag(text string, index int) (string, string, int, error) {
	index = skipHorizontalWhitespace(text, index)
	start := index
	for index < len(text) {
		char := text[index]
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '_') {
			break
		}
		index++
	}
	key := text[start:index]
	index = skipHorizontalWhitespace(text, index)
	if key == "" || index == len(text) || text[index] != '"' {
		return "", "", index, fmt.Errorf("invalid PGN tag")
	}

	var value strings.Builder
	for index++; index < len(text); index++ {
		switch char := text[index]; char {
		case '\n', '\r':
			return "", "", index, fmt.Errorf("unterminated PGN tag %q", key)
		case '\\':
			index++
			if index == len(text) || (text[index] != '"' && text[index] != '\\') {
				return "", "", index, fmt.Errorf("invalid PGN tag escape")
			}
			value.WriteByte(text[index])
		case '"':
			index = skipHorizontalWhitespace(text, index+1)
			if index == len(text) || text[index] != ']' {
				return "", "", index, fmt.Errorf("expected PGN tag closing bracket")
			}
			return key, value.String(), index + 1, nil
		default:
			value.WriteByte(char)
		}
	}
	return "", "", index, fmt.Errorf("unterminated PGN tag %q", key)
}

func skipHorizontalWhitespace(text string, index int) int {
	for index < len(text) && (text[index] == ' ' || text[index] == '\t') {
		index++
	}
	return index
}

// UsePlayerNames fills names absent from the PGN using source metadata.
func (g *Game) UsePlayerNames(white, black string) {
	if g.White == "?" {
		g.White = playerName(white)
	}
	if g.Black == "?" {
		g.Black = playerName(black)
	}
	g.Fingerprint = fingerprint(*g)
}
