package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	checkServer = "platform"
	checkTool   = "run_checks"
	// CheckToolName 是 AI 看到的检查工具名称。
	CheckToolName = "mcp__" + checkServer + "__" + checkTool
)

const checkToolDesc = "整理代码，并运行仓库配置的编译、Lint 和测试，返回是否通过和失败原因。没有参数。写完一组完整的改动后再调用，不要每改一个文件就调用。"

// serveCheck 在本机随机端口提供只有一个工具的 MCP 服务，AI 只能运行平台配置的检查，不能执行其他命令。
// 检查由后端进程执行，因此随 ctx 一起停止，也不会接触 AI 进程中的 API Key。
func serveCheck(ctx context.Context, check func(context.Context) string) (config string, stop func(), err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	path := "/" + rand.Text() // 防止本机其他程序调用
	mux := http.NewServeMux()
	var mu sync.Mutex
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		handleRPC(w, r, check)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() { _ = srv.Serve(ln) }()
	raw, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{
		checkServer: map[string]string{"type": "http", "url": "http://" + ln.Addr().String() + path},
	}})
	return string(raw), func() { _ = srv.Close() }, nil
}

func handleRPC(w http.ResponseWriter, r *http.Request, check func(context.Context) string) {
	var req struct {
		Id     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			ProtocolVersion string `json:"protocolVersion"`
			Name            string `json:"name"`
		} `json:"params"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(req.Id) == 0 { // 通知不需要回复
		w.WriteHeader(http.StatusAccepted)
		return
	}
	res := map[string]any{"jsonrpc": "2.0", "id": req.Id}
	switch {
	case req.Method == "initialize":
		res["result"] = map[string]any{"protocolVersion": req.Params.ProtocolVersion,
			"capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": checkServer, "version": "1"}}
	case req.Method == "ping":
		res["result"] = map[string]any{}
	case req.Method == "tools/list":
		res["result"] = map[string]any{"tools": []any{map[string]any{"name": checkTool, "description": checkToolDesc,
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}}}}
	case req.Method == "tools/call" && req.Params.Name == checkTool:
		streamCheck(w, r, res, check)
		return
	default:
		res["error"] = map[string]any{"code": -32601, "message": "method not found"}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// streamCheck 用事件流返回结果，检查期间定时发送注释，避免耗时较长时连接超时。
func streamCheck(w http.ResponseWriter, r *http.Request, res map[string]any, check func(context.Context) string) {
	flusher := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	_ = flusher.Flush()
	done := make(chan string, 1)
	go func() { done <- check(r.Context()) }()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case text := <-done: // 即使连接断开也等待检查停止，避免与后续操作同时修改代码
			res["result"] = map[string]any{"content": []any{map[string]string{"type": "text", "text": text}}}
			raw, _ := json.Marshal(res)
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", raw)
			_ = flusher.Flush()
			return
		case <-tick.C:
			_, _ = fmt.Fprint(w, ": running\n\n")
			_ = flusher.Flush()
		}
	}
}
