// Package agent 封装 AI 执行工具。
package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
)

var ErrNoKey = errors.New("没有设置 DEEPSEEK_API_KEY。请在启动后端的终端里设置后重启后端，再点击重试")

type Request struct {
	Dir    string // 工作目录，AI 只能读取其中的文件
	System string
	Prompt string
	Schema string // 返回值的 JSON Schema
	Write  bool   // 是否允许修改 Dir 中的文件
	// SessionID 是本次会话的 UUID，可以为空。ResumePrompt 不为空且会话记录存在时，接着原会话执行，
	// 用它代替 Prompt；记录不存在时重新开始
	SessionID, ResumePrompt string
	// Check 供 AI 在编写过程中运行检查，返回给 AI 看的结果；为空时不提供
	Check func(context.Context) string
	// OnUsage 在执行过程中报告到目前为止的累计用量，可以为空
	OnUsage func(Usage)
}

// Usage 是一次任务的 token 用量，取自模型服务返回的数据。
type Usage struct {
	Model                                string
	Input, CacheRead, CacheWrite, Output int64 // Input 不含缓存
	// Context 是最近一次模型请求的上下文大小（输入 + 缓存读写），没有收到模型响应时为 0。
	// 用于判断会话上下文是否接近模型上限。
	Context int64
	Partial bool // 任务被中断，只统计到已收到的部分
}

func (u Usage) Total() int64 { return u.Input + u.CacheRead + u.CacheWrite + u.Output }

// Runner 执行一次 AI 任务，返回符合 Schema 的 JSON。失败时也返回已产生的用量。
type Runner interface {
	Run(ctx context.Context, req Request, progress func(string)) (json.RawMessage, Usage, error)
}

// Claude 通过 Claude Code CLI 执行任务，模型由 BaseURL 指向的服务提供。
type Claude struct {
	Bin, BaseURL, Model string
	ConfigDir           string // 独立的配置目录，不使用本机的 Claude 设置和登录
	APIKey              func() string
	Tracker             proc.Tracker
}

func (c *Claude) Run(ctx context.Context, req Request, progress func(string)) (json.RawMessage, Usage, error) {
	key := c.APIKey()
	if key == "" {
		return nil, Usage{}, ErrNoKey
	}
	if err := os.MkdirAll(c.ConfigDir, 0o700); err != nil {
		return nil, Usage{}, err
	}
	mode, tools := "dontAsk", "Read,Grep,Glob"
	if req.Write {
		mode, tools = "acceptEdits", tools+",Edit,Write"
	}
	args := []string{"-p",
		"--output-format", "stream-json", "--verbose",
		"--restricted", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands",
		"--permission-mode", mode, "--tools", tools,
		"--append-system-prompt", req.System + narrationPrompt, "--json-schema", req.Schema}
	if req.Check != nil {
		config, stop, err := serveCheck(ctx, req.Check)
		if err != nil {
			return nil, Usage{}, fmt.Errorf("无法启动检查工具：%w", err)
		}
		defer stop()
		args = append(args, "--mcp-config", config, "--allowedTools", CheckToolName)
	}
	prompt := req.Prompt
	if req.SessionID != "" {
		if req.ResumePrompt != "" && c.hasSession(req.SessionID) {
			prompt = req.ResumePrompt
			args = append(args, "--resume", req.SessionID)
			progress("接着上次中断的地方继续")
		} else {
			args = append(args, "--session-id", req.SessionID)
		}
	}
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Dir = req.Dir
	cmd.Env = c.env(key)
	cmd.Stdin = strings.NewReader(prompt)
	proc.KillGroupOnCancel(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, Usage{}, err
	}
	if err := cmd.Start(); err != nil {
		return nil, Usage{}, fmt.Errorf("无法启动 Claude Code CLI：%w", err)
	}
	defer c.Tracker.Add(cmd)()
	res, usage, readErr := readEvents(stdout, req.Dir, progress, func(u Usage) {
		if req.OnUsage != nil {
			u.Model = c.Model
			req.OnUsage(u)
		}
	})
	usage.Model = c.Model
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, usage, ctx.Err()
	case res != nil && res.IsError:
		return nil, usage, fmt.Errorf("AI 执行失败：%s", clean(res.Result))
	case waitErr != nil:
		return nil, usage, fmt.Errorf("AI 执行失败：%s", clean(stderr.String()+" "+waitErr.Error()))
	case readErr != nil:
		return nil, usage, fmt.Errorf("读取 AI 输出失败：%w", readErr)
	case res == nil || len(res.Output) == 0:
		return nil, usage, errors.New("AI 没有返回结构化结果")
	}
	return res.Output, usage, nil
}

func (c *Claude) hasSession(id string) bool {
	files, _ := filepath.Glob(filepath.Join(c.ConfigDir, "projects", "*", id+".jsonl"))
	return len(files) > 0
}

// env 只传递必要的变量，避免把数据库连接等信息交给子进程，也避免继承 ANTHROPIC_*。
func (c *Claude) env(key string) []string {
	var env []string
	for _, k := range []string{"HOME", "PATH", "TMPDIR", "USER", "LANG", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY",
		"http_proxy", "https_proxy", "no_proxy"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	// 检查工具在本机，不能经过代理
	noProxy := strings.Trim(os.Getenv("NO_PROXY")+","+os.Getenv("no_proxy")+",127.0.0.1", ",")
	return append(env,
		"NO_PROXY="+noProxy, "no_proxy="+noProxy,
		"MCP_TOOL_TIMEOUT=3600000", // 检查命令有自己的超时时间
		"CLAUDE_CONFIG_DIR="+c.ConfigDir,
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"ANTHROPIC_BASE_URL="+c.BaseURL,
		"ANTHROPIC_AUTH_TOKEN="+key,
		"ANTHROPIC_MODEL="+c.Model,
		"ANTHROPIC_DEFAULT_OPUS_MODEL="+c.Model,
		"ANTHROPIC_DEFAULT_SONNET_MODEL="+c.Model,
		"ANTHROPIC_DEFAULT_HAIKU_MODEL="+c.Model,
		"CLAUDE_CODE_SUBAGENT_MODEL="+c.Model,
	)
}

type result struct {
	IsError bool            `json:"is_error"`
	Result  string          `json:"result"`
	Output  json.RawMessage `json:"structured_output"`
	Usage   apiUsage        `json:"usage"`
	// 按模型统计，包含 CLI 的辅助调用，比 usage 完整
	ModelUsage map[string]struct {
		Input      int64 `json:"inputTokens"`
		CacheRead  int64 `json:"cacheReadInputTokens"`
		CacheWrite int64 `json:"cacheCreationInputTokens"`
		Output     int64 `json:"outputTokens"`
	} `json:"modelUsage"`
}

type apiUsage struct {
	Input      int64 `json:"input_tokens"`
	CacheRead  int64 `json:"cache_read_input_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
	Output     int64 `json:"output_tokens"`
}

func (u *Usage) add(a apiUsage) {
	u.Input += a.Input
	u.CacheRead += a.CacheRead
	u.CacheWrite += a.CacheWrite
	u.Output += a.Output
}

// totalUsage 优先使用最终结果中的合计；没有最终结果时，累加已收到的消息。
func totalUsage(res *result, messages map[string]apiUsage) Usage {
	var u Usage
	if res == nil {
		u.Partial = true
		for _, m := range messages {
			u.add(m)
		}
		return u
	}
	for _, m := range res.ModelUsage {
		u.add(apiUsage(m))
	}
	if u.Total() == 0 {
		u.add(res.Usage)
	}
	return u
}

func readEvents(r io.Reader, dir string, progress func(string), onUsage func(Usage)) (*result, Usage, error) {
	var res *result
	var context int64
	messages := map[string]apiUsage{} // 同一条消息会分多次输出，按 ID 去重
	br := bufio.NewReader(r)
	finish := func() Usage {
		u := totalUsage(res, messages)
		u.Context = context
		return u
	}
	for {
		line, err := br.ReadBytes('\n')
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Id      string   `json:"id"`
				Usage   apiUsage `json:"usage"`
				Content []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
					Text  string `json:"text"`
					Input struct {
						FilePath string `json:"file_path"`
						Pattern  string `json:"pattern"`
					} `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		// 忽略非 JSON 行和不认识的事件，兼容 CLI 的附加输出。
		if json.Unmarshal(line, &ev) == nil {
			switch ev.Type {
			case "assistant":
				if messages[ev.Message.Id] != ev.Message.Usage {
					messages[ev.Message.Id] = ev.Message.Usage
					onUsage(totalUsage(nil, messages))
				}
				context = ev.Message.Usage.Input + ev.Message.Usage.CacheRead + ev.Message.Usage.CacheWrite
				for _, c := range ev.Message.Content {
					if text := narration(c.Text); c.Type == "text" && text != "" {
						progress(NarrationPrefix + text)
					}
					if c.Type != "tool_use" {
						continue
					}
					switch c.Name {
					case "Read":
						progress("正在阅读 " + relative(dir, c.Input.FilePath))
					case "Edit", "Write":
						progress("正在修改 " + relative(dir, c.Input.FilePath))
					case "Grep", "Glob":
						progress("正在搜索 " + c.Input.Pattern)
					case "StructuredOutput":
						progress("正在整理结果")
					}
				}
			case "result":
				res = &result{}
				if err := json.Unmarshal(line, res); err != nil {
					return nil, finish(), err
				}
			}
		}
		if err == io.EOF {
			return res, finish(), nil
		}
		if err != nil {
			return res, finish(), err
		}
	}
}

// 让用户能看懂 AI 在做什么。
const narrationPrompt = `

工作过程说明：每次开始一项新的工作前（例如阅读某部分代码、开始修改、处理某个问题），先用一句不超过 40 字的简体中文说明接下来做什么和原因，再调用工具。不要每次调用工具都说明。`

// NarrationPrefix 标记 AI 对自己动作的说明，前端据此突出显示。
const NarrationPrefix = "说明："

// narration 把 AI 的说明压缩成一行。
func narration(s string) string {
	s = strings.ReplaceAll(strings.Join(strings.Fields(gitops.Redact(s)), " "), "\x00", "")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}

func relative(dir, path string) string {
	if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return path
}

func clean(s string) string {
	s = strings.TrimSpace(gitops.Redact(s))
	if r := []rune(s); len(r) > 1000 {
		s = string(r[len(r)-1000:])
	}
	return s
}
