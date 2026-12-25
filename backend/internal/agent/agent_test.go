package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fake(t *testing.T, script string) *Claude {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return &Claude{Bin: bin, BaseURL: "http://x", Model: "m", ConfigDir: t.TempDir(), APIKey: func() string { return "key" }}
}

func TestRunParsesEventsAndIsolatesEnv(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "inherited")
	t.Setenv("DATABASE_URL", "secret")
	dir := t.TempDir()
	c := fake(t, `[ -z "$ANTHROPIC_API_KEY$DATABASE_URL" ] && [ "$ANTHROPIC_AUTH_TOKEN" = key ] || exit 9
[ "$(cat)" = hello ] || exit 8
echo 'not json'
echo '{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"x"},{"type":"text","text":"先看入口，\\n再修改"},{"type":"tool_use","name":"Read","input":{"file_path":"`+dir+`/a.go"}}]}}'
echo '{"type":"result","is_error":false,"result":"","structured_output":{"reply":"ok"}}'
`)
	var progress []string
	out, _, err := c.Run(context.Background(), Request{Dir: dir, Prompt: "hello"}, func(s string) { progress = append(progress, s) })
	if err != nil || string(out) != `{"reply":"ok"}` {
		t.Fatalf("%s, %v", out, err)
	}
	if !slices.Equal(progress, []string{"说明：先看入口， 再修改", "正在阅读 a.go"}) {
		t.Fatalf("progress %v", progress)
	}
}

func TestRunErrors(t *testing.T) {
	ctx := context.Background()
	noop := func(string) {}
	c := fake(t, `echo '{"type":"result","is_error":true,"result":"401 bad sk-abcdefghijklmnopqrstuvwx"}'; exit 1`)
	if _, _, err := c.Run(ctx, Request{Dir: t.TempDir()}, noop); err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "sk-abc") {
		t.Fatalf("got %v", err)
	}
	if _, _, err := fake(t, `echo '{"type":"result","result":"text"}'`).Run(ctx, Request{Dir: t.TempDir()}, noop); err == nil {
		t.Fatal("missing output accepted")
	}
	c.APIKey = func() string { return "" }
	if _, _, err := c.Run(ctx, Request{}, noop); !errors.Is(err, ErrNoKey) {
		t.Fatalf("got %v", err)
	}
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := fake(t, `sleep 30`).Run(short, Request{Dir: t.TempDir()}, noop); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("got %v after %s", err, time.Since(start))
	}
}

func TestRunResumesExistingSession(t *testing.T) {
	c := fake(t, `echo "$* $(cat)" > "$CLAUDE_CONFIG_DIR/out"; echo '{"type":"result","structured_output":{}}'`)
	run := func() string {
		t.Helper()
		if _, _, err := c.Run(t.Context(), Request{Dir: t.TempDir(), Prompt: "full", SessionID: "s1", ResumePrompt: "go on"}, func(string) {}); err != nil {
			t.Fatal(err)
		}
		out, _ := os.ReadFile(filepath.Join(c.ConfigDir, "out"))
		return string(out)
	}
	if out := run(); !strings.Contains(out, "--session-id s1") || !strings.Contains(out, "full") {
		t.Fatalf("missing session was resumed: %s", out)
	}
	dir := filepath.Join(c.ConfigDir, "projects", "x")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s1.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := run(); !strings.Contains(out, "--resume s1") || !strings.Contains(out, "go on") || strings.Contains(out, "full") {
		t.Fatalf("session was not resumed: %s", out)
	}
}

func TestRunReportsUsage(t *testing.T) {
	// 同一条消息输出两次，只能计一次
	messages := `echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":5,"cache_read_input_tokens":7,"output_tokens":1}}}'
echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":5,"cache_read_input_tokens":7,"output_tokens":2}}}'
echo '{"type":"assistant","message":{"id":"m2","usage":{"input_tokens":10,"output_tokens":3}}}'
`
	usage := `"usage":{"input_tokens":15,"cache_read_input_tokens":7,"cache_creation_input_tokens":4,"output_tokens":9}`
	for name, tc := range map[string]struct {
		script string
		want   Usage
	}{
		"interrupted": {messages + "exit 1", Usage{Model: "m", Input: 15, CacheRead: 7, Output: 5, Context: 10, Partial: true}},
		"result":      {messages + `echo '{"type":"result","structured_output":{},` + usage + `}'`, Usage{Model: "m", Input: 15, CacheRead: 7, CacheWrite: 4, Output: 9, Context: 10}},
		"failed":      {messages + `echo '{"type":"result","is_error":true,` + usage + `}'`, Usage{Model: "m", Input: 15, CacheRead: 7, CacheWrite: 4, Output: 9, Context: 10}},
		"model usage": {`echo '{"type":"result","structured_output":{},` + usage + `,"modelUsage":{"a":{"inputTokens":20,"outputTokens":1},"b":{"inputTokens":1,"cacheReadInputTokens":2,"cacheCreationInputTokens":3,"outputTokens":4}}}'`,
			Usage{Model: "m", Input: 21, CacheRead: 2, CacheWrite: 3, Output: 5}},
	} {
		var live []int64
		req := Request{Dir: t.TempDir(), OnUsage: func(u Usage) { live = append(live, u.Total()) }}
		if _, got, _ := fake(t, tc.script).Run(t.Context(), req, func(string) {}); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
		if name != "model usage" && !slices.Equal(live, []int64{13, 14, 27}) {
			t.Errorf("%s: live usage %v", name, live)
		}
	}
}
