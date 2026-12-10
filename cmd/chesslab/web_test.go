package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWebHandler(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	handler := serveWeb(api, fstest.MapFS{
		"index.html":        {Data: []byte("<main>Chess Lab</main>")},
		"assets/example.js": {Data: []byte("export {};")},
	})
	for _, test := range []struct {
		path, body string
		status     int
	}{
		{"/", "Chess Lab", 200},
		{"/games/game-id/review", "Chess Lab", 200},
		{"/assets/example.js", "export", 200},
		{"/assets/missing.js", "404", 404},
		{"/api/v1/games/missing", "", 204},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "http://localhost:8787"+test.path, nil))
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.body) {
			t.Errorf("%s: HTTP %d, %s", test.path, response.Code, response.Body.String())
		}
	}
}

func TestPackagedWebAssets(t *testing.T) {
	if _, err := fs.Stat(embeddedAssets, "assets/dist/index.html"); err != nil {
		t.Skip("run make build to generate the embedded release")
	}
	handler := webHandler(http.NotFoundHandler())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "http://localhost:8787/games/example/review", nil))
	if response.Code != 200 || !strings.Contains(response.Body.String(), "<title>Chess Lab</title>") {
		t.Fatalf("packaged review route: HTTP %d, %s", response.Code, response.Body.String())
	}
}
