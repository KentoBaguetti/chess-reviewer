// Package engine defines the search interface independently of an engine protocol.
package engine

import "context"

type Evaluator interface {
	Search(context.Context, Request) (Result, error)
}

type Request struct {
	InitialFEN  string
	Moves       []string
	SearchMoves []string
	Depth       int
	Nodes       int
	MultiPV     int
	Interactive bool
	Elo         int // Zero uses full engine strength.
}

type RatingRange struct {
	Min int
	Max int
}

type Result struct {
	Name        string
	BestMove    string
	Lines       []Line
	RatingRange RatingRange
}

type Line struct {
	Rank  int      `json:"rank"`
	Depth int      `json:"depth"`
	Score Score    `json:"score"`
	Moves []string `json:"moves"`
}

// Score uses the side to move at the search root as its perspective.
type Score struct {
	Centipawns *int  `json:"centipawns,omitempty"`
	Mate       *int  `json:"mate,omitempty"`
	Bound      Bound `json:"bound,omitempty"`
	WDL        *WDL  `json:"wdl,omitempty"`
}

type Bound string

const (
	LowerBound Bound = "lower"
	UpperBound Bound = "upper"
)

type WDL struct {
	Wins   int `json:"wins"`
	Draws  int `json:"draws"`
	Losses int `json:"losses"`
}
