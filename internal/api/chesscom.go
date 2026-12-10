package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"chesslab/internal/importer/chesscom"
)

func (s *Server) RegisterChessCom(client *chesscom.Client) {
	s.jobs.Register("chesscom", client.Run)
	s.Mux.HandleFunc("POST "+Prefix+"/imports/chesscom", s.importChessCom)
}

func (s *Server) importChessCom(w http.ResponseWriter, r *http.Request) {
	var input chesscom.Request
	if !Decode(w, r, &input) {
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if !ValidUsername(input.Username) {
		WriteError(w, http.StatusBadRequest, "invalid_username", "Enter a valid Chess.com username.", false)
		return
	}
	payload, _ := json.Marshal(input)
	job, err := s.jobs.Submit(r.Context(), "chesscom", strings.ToLower(input.Username)+":"+strconv.FormatBool(input.Older), nil, payload, false)
	if err != nil {
		StoreError(w, err)
		return
	}
	if err := s.store.SetSettings(r.Context(), nil, &input.Username); err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, struct {
		JobID string `json:"jobId"`
	}{JobID: job.ID})
}
