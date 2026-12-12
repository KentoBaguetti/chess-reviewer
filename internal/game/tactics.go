package game

// rays lists enemy pieces along each attack direction, continuing through
// one enemy for line tactics. Friendly pieces always block the ray.
func (p Position) rays(from string) [][]int {
	start := parseSquare(from)
	if start < 0 || p.board[start] == 0 {
		return nil
	}
	piece := p.board[start]
	dirs := kingDirections
	sliding := false
	switch kind(piece) {
	case 'P':
		step := 1
		if isBlack(piece) {
			step = -1
		}
		dirs = []direction{{1, step}, {-1, step}}
	case 'N':
		dirs = knightDirections
	case 'B':
		dirs = diagonal
		sliding = true
	case 'R':
		dirs = straight
		sliding = true
	case 'Q':
		sliding = true
	}
	var rays [][]int
	for _, d := range dirs {
		var ray []int
		for s := stepSquare(start, d); s >= 0; s = stepSquare(s, d) {
			if other := p.board[s]; other != 0 {
				if isBlack(other) == isBlack(piece) {
					break
				}
				ray = append(ray, s)
			}
			if !sliding || len(ray) == 2 {
				break
			}
		}
		if len(ray) > 0 {
			rays = append(rays, ray)
		}
	}
	return rays
}

// AttackTargets returns directly attacked enemy pieces other than pawns.
func (p Position) AttackTargets(from string) []string {
	var targets []string
	for _, ray := range p.rays(from) {
		if kind(p.board[ray[0]]) != 'P' {
			targets = append(targets, squareName(ray[0]))
		}
	}
	return targets
}

// LineTactic requires the subsequent capture to match the king alignment.
func (p Position) LineTactic(from, captured string) string {
	for _, ray := range p.rays(from) {
		if len(ray) != 2 {
			continue
		}
		if kind(p.board[ray[1]]) == 'K' && squareName(ray[0]) == captured {
			return "Pin"
		}
		if kind(p.board[ray[0]]) == 'K' && squareName(ray[1]) == captured {
			return "Skewer"
		}
	}
	return ""
}
