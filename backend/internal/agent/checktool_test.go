package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCheckTool(t *testing.T) {
	calls := 0
	cfg, stop, err := serveCheck(t.Context(), func(context.Context) string { calls++; return "全部通过" })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var c struct {
		Servers map[string]struct{ URL string } `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(cfg), &c); err != nil {
		t.Fatal(err)
	}
	url := c.Servers["platform"].URL
	post := func(url, body string) (int, string) {
		t.Helper()
		res, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"run_checks"}}`
	if code, body := post(url, call); code != 200 || !strings.Contains(body, "全部通过") || calls != 1 {
		t.Fatalf("%d %s", code, body)
	}
	if _, body := post(url, strings.Replace(call, "run_checks", "rm", 1)); !strings.Contains(body, "error") || calls != 1 {
		t.Fatalf("unknown tool: %s", body)
	}
	if code, _ := post(url[:strings.LastIndex(url, "/")+1]+"guess", call); code != 404 || calls != 1 {
		t.Fatalf("wrong path accepted: %d", code)
	}
	if code, _ := post(url, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Fatalf("notification: %d", code)
	}
}
