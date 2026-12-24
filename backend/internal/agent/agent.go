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
}

// Runner 执行一次 AI 任务，返回符合 Schema 的 JSON。
type Runner interface {
	Run(ctx context.Context, req Request, progress func(string)) (json.RawMessage, error)
}

// Claude 通过 Claude Code CLI 执行任务，模型由 BaseURL 指向的服务提供。
type Claude struct {
	Bin, BaseURL, Model string
	ConfigDir           string // 独立的配置目录，不使用本机的 Claude 设置和登录
	APIKey              func() string
}

func (c *Claude) Run(ctx context.Context, req Request, progress func(string)) (json.RawMessage, error) {
	key := c.APIKey()
	if key == "" {
		return nil, ErrNoKey
	}
	if err := os.MkdirAll(c.ConfigDir, 0o700); err != nil {
		return nil, err
	}
	mode, tools := "dontAsk", "Read,Grep,Glob"
	if req.Write {
		mode, tools = "acceptEdits", tools+",Edit,Write"
	}
	cmd := exec.CommandContext(ctx, c.Bin, "-p",
		"--output-format", "stream-json", "--verbose",
		"--restricted", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands",
		"--permission-mode", mode, "--tools", tools,
		"--append-system-prompt", req.System, "--json-schema", req.Schema)
	cmd.Dir = req.Dir
	cmd.Env = c.env(key)
	cmd.Stdin = strings.NewReader(req.Prompt)
	proc.KillGroupOnCancel(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("无法启动 Claude Code CLI：%w", err)
	}
	res, readErr := readEvents(stdout, req.Dir, progress)
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case res != nil && res.IsError:
		return nil, fmt.Errorf("AI 执行失败：%s", clean(res.Result))
	case waitErr != nil:
		return nil, fmt.Errorf("AI 执行失败：%s", clean(stderr.String()+" "+waitErr.Error()))
	case readErr != nil:
		return nil, fmt.Errorf("读取 AI 输出失败：%w", readErr)
	case res == nil || len(res.Output) == 0:
		return nil, errors.New("AI 没有返回结构化结果")
	}
	return res.Output, nil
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
	return append(env,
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
}

func readEvents(r io.Reader, dir string, progress func(string)) (*result, error) {
	var res *result
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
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
				for _, c := range ev.Message.Content {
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
					return nil, err
				}
			}
		}
		if err == io.EOF {
			return res, nil
		}
		if err != nil {
			return res, err
		}
	}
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
