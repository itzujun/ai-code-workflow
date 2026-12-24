package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	h := LocalOnly([]string{"http://localhost:5173"})(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	cases := []struct {
		name, host, origin string
		want               int
	}{
		{"local without origin", "127.0.0.1:8888", "", 200},
		{"allowed origin", "localhost:8888", "http://localhost:5173", 200},
		{"foreign origin", "127.0.0.1:8888", "https://evil.example", 403},
		{"null origin", "127.0.0.1:8888", "null", 403},
		{"dns rebinding", "evil.example:8888", "", 403},
		{"lookalike host", "localhost.evil.example", "", 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/repos", nil)
			r.Host = c.host
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			w := httptest.NewRecorder()
			h(w, r)
			if w.Code != c.want {
				t.Fatalf("got %d, want %d", w.Code, c.want)
			}
		})
	}
}
