package chesscom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"chesslab/internal/game"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
)

const BaseURL = "https://api.chess.com"

type gameStore interface {
	AddGame(context.Context, game.Game) (game.Game, bool, error)
}

type Client struct {
	http  *http.Client
	base  *url.URL
	store gameStore
	wait  func(context.Context, time.Duration) error
}

func New(client *http.Client, base string, store gameStore) (*Client, error) {
	if base == "" {
		base = BaseURL
	}
	api, err := url.Parse(base)
	if err != nil || api.Host == "" || api.User != nil || api.RawQuery != "" || api.Fragment != "" ||
		(api.Scheme != "http" && api.Scheme != "https") || (api.Path != "" && api.Path != "/") {
		return nil, errors.New("invalid Chess.com API base URL")
	}
	api.Path = ""
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	restricted := *client
	restricted.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if !strings.EqualFold(next.URL.Host, api.Host) || next.URL.Scheme != api.Scheme ||
			next.URL.User != nil || len(via) > 3 {
			return http.ErrUseLastResponse
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(next, via)
		}
		return nil
	}
	return &Client{http: &restricted, base: api, store: store, wait: waitContext}, nil
}

type Request struct {
	Username string `json:"username"`
	Older    bool   `json:"older"`
}

type Player struct {
	Username string `json:"username"`
	Rating   int    `json:"rating"`
}

type archiveGame struct {
	URL         string `json:"url"`
	PGN         string `json:"pgn"`
	Rules       string `json:"rules"`
	Rated       bool   `json:"rated"`
	TimeClass   string `json:"time_class"`
	TimeControl string `json:"time_control"`
	EndTime     int64  `json:"end_time"`
	White       Player `json:"white"`
	Black       Player `json:"black"`
}

type progress func(context.Context, int, int, string, *jobs.Counts) error

func (c *Client) Run(ctx context.Context, job jobs.Job, reporter *jobs.Reporter) error {
	var request Request
	if err := json.Unmarshal(job.Input, &request); err != nil {
		return err
	}
	return c.refresh(ctx, request, reporter.Update)
}

func (c *Client) refresh(ctx context.Context, request Request, report progress) error {
	var counts jobs.Counts
	if err := report(ctx, 0, 0, "loading_archives", &counts); err != nil {
		return err
	}
	username := strings.ToLower(request.Username)
	prefix := "/pub/player/" + url.PathEscape(username) + "/games/"
	var listing struct {
		Archives []string `json:"archives"`
	}
	if err := c.get(ctx, c.base.String()+prefix+"archives", &listing); err != nil {
		var remote *jobs.Failure
		if errors.As(err, &remote) && remote.Code == "archive_unavailable" {
			return &jobs.Failure{Code: "unknown_username", Message: "Chess.com did not find this player's archives."}
		}
		return err
	}
	archives := c.months(listing.Archives, prefix)
	var failure error
	for index, archive := range archives {
		if err := report(ctx, index, len(archives), "importing", &counts); err != nil {
			return err
		}
		var response struct {
			Games []archiveGame `json:"games"`
		}
		if err := c.get(ctx, archive, &response); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			counts.Failed++
			if failure == nil {
				failure = err
			}
			var remote *jobs.Failure
			if errors.As(err, &remote) && remote.Code == "rate_limited" {
				if err := report(ctx, index+1, len(archives), "importing", &counts); err != nil {
					return err
				}
				break
			}
			if err := report(ctx, index+1, len(archives), "importing", &counts); err != nil {
				return err
			}
			continue
		}
		slices.SortStableFunc(response.Games, func(a, b archiveGame) int {
			return compareTimes(b.EndTime, a.EndTime)
		})
		for _, archived := range response.Games {
			if err := ctx.Err(); err != nil {
				return err
			}
			if archived.Rules != "chess" || !archived.Rated || archived.TimeClass != "rapid" {
				counts.Skipped++
				continue
			}
			g, err := normalize(archived, username)
			if err != nil {
				counts.Failed++
				continue
			}
			_, existing, err := c.store.AddGame(ctx, g)
			if errors.Is(err, sqlite.ErrConflict) {
				counts.Failed++
				continue
			}
			if err != nil {
				if progressErr := report(ctx, index, len(archives), "importing", &counts); progressErr != nil {
					return progressErr
				}
				return err
			}
			if existing {
				counts.Existing++
			} else {
				counts.Imported++
			}
			selected := counts.Imported
			if !request.Older {
				selected += counts.Existing
			}
			if selected >= 10 {
				if err := report(ctx, index+1, len(archives), "importing", &counts); err != nil {
					return err
				}
				return failure
			}
		}
		if err := report(ctx, index+1, len(archives), "importing", &counts); err != nil {
			return err
		}
	}
	return failure
}

func compareTimes(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func normalize(archived archiveGame, username string) (game.Game, error) {
	g, err := game.ParsePGN(archived.PGN, nil)
	if err != nil {
		return game.Game{}, err
	}
	key := game.ChessComSourceKey(archived.URL)
	if g.SourceKey != "" && key != "" && g.SourceKey != key {
		return game.Game{}, errors.New("Chess.com source URL disagrees with the PGN")
	}
	if g.SourceKey == "" {
		g.SourceKey = key
	}
	if archived.White.Username != "" && g.White != "?" && !strings.EqualFold(g.White, archived.White.Username) ||
		archived.Black.Username != "" && g.Black != "?" && !strings.EqualFold(g.Black, archived.Black.Username) {
		return game.Game{}, errors.New("Chess.com player metadata disagrees with the PGN")
	}
	if g.White == "?" && archived.White.Username != "" || g.Black == "?" && archived.Black.Username != "" {
		g.UsePlayerNames(archived.White.Username, archived.Black.Username)
	}
	if archived.White.Rating > 0 {
		g.WhiteRating = &archived.White.Rating
	}
	if archived.Black.Rating > 0 {
		g.BlackRating = &archived.Black.Rating
	}
	if g.PlayedAt == nil && archived.EndTime > 0 {
		endedAt := time.Unix(archived.EndTime, 0).UTC()
		g.PlayedAt = &endedAt
		if g.DateKey == "" {
			g.DateKey = endedAt.Format(time.DateOnly)
		}
	}
	g.Rated = &archived.Rated
	g.TimeClass = &archived.TimeClass
	g.SetTimeControl(archived.TimeControl)
	g.Source = "chesscom"
	switch {
	case strings.EqualFold(username, g.White) && !strings.EqualFold(username, g.Black):
		side := "white"
		g.AssignColor(&side)
	case strings.EqualFold(username, g.Black) && !strings.EqualFold(username, g.White):
		side := "black"
		g.AssignColor(&side)
	default:
		return game.Game{}, errors.New("the archived game does not identify the requested player")
	}
	return g, nil
}

func (c *Client) months(values []string, prefix string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		month, err := url.Parse(value)
		if err != nil || month.User != nil || !strings.EqualFold(month.Host, c.base.Host) ||
			month.Scheme != c.base.Scheme || month.RawQuery != "" || month.Fragment != "" ||
			!strings.HasPrefix(month.Path, prefix) {
			continue
		}
		date := strings.TrimPrefix(month.Path, prefix)
		if _, err := time.Parse("2006/01", date); err != nil {
			continue
		}
		if _, present := seen[date]; !present {
			seen[date] = struct{}{}
			result = append(result, c.base.String()+prefix+date)
		}
	}
	slices.Sort(result)
	slices.Reverse(result)
	return result
}

func (c *Client) get(ctx context.Context, endpoint string, into any) error {
	const attempts = 3
	for attempt := 0; attempt < attempts; attempt++ {
		status, wait, err := c.getOnce(ctx, endpoint, into)
		if err == nil || ctx.Err() != nil {
			return err
		}
		if attempt == attempts-1 || status >= 300 && status < 500 && status != http.StatusTooManyRequests ||
			wait > 2*time.Second {
			return err
		}
		if wait == 0 {
			wait = time.Duration(attempt+1) * 250 * time.Millisecond
		}
		if err := c.wait(ctx, wait); err != nil {
			return err
		}
	}
	return errors.New("Chess.com request did not finish")
}

func (c *Client) getOnce(ctx context.Context, endpoint string, into any) (int, time.Duration, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, err
	}
	request.Header.Set("User-Agent", "ChessLab/0.1 (local chess training)")
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return 0, 0, ctx.Err()
		}
		return 0, 0, &jobs.Failure{Code: "chesscom_unavailable", Message: "Chess.com could not be reached. Try again or import a PGN.", Retryable: true}
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		decoder := json.NewDecoder(io.LimitReader(response.Body, 24<<20))
		if err := decoder.Decode(into); err != nil {
			return response.StatusCode, 0, &jobs.Failure{Code: "invalid_archive", Message: "Chess.com returned an unreadable archive.", Retryable: true}
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			return response.StatusCode, 0, &jobs.Failure{Code: "invalid_archive", Message: "Chess.com returned an unreadable archive.", Retryable: true}
		}
		return response.StatusCode, 0, nil
	}
	status := response.StatusCode
	switch status {
	case http.StatusNotFound, http.StatusGone:
		return status, 0, &jobs.Failure{Code: "archive_unavailable", Message: "Chess.com did not find this archive."}
	case http.StatusTooManyRequests:
		return status, retryDelay(response.Header.Get("Retry-After")), &jobs.Failure{
			Code: "rate_limited", Message: "Chess.com is rate limiting requests. Try again later.", Retryable: true,
		}
	default:
		return status, 0, &jobs.Failure{Code: "chesscom_unavailable",
			Message: fmt.Sprintf("Chess.com returned HTTP %d. Try again or import a PGN.", status), Retryable: status >= 500}
	}
}

func retryDelay(value string) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		if seconds > 2 {
			return 3 * time.Second
		}
		return time.Duration(seconds) * time.Second
	}
	if deadline, err := http.ParseTime(value); err == nil && deadline.After(time.Now()) {
		return time.Until(deadline)
	}
	return 0
}

func waitContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
