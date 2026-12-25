package config

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest"
)

type Config struct {
	rest.RestConf
	DataSource     string
	DataDir        string `json:",optional"`
	AllowedOrigins []string
	Worker         WorkerConf
	AI             AIConf
}

// AIConf 是服务端 AI 的配置。API Key 只从环境变量 DEEPSEEK_API_KEY 读取。
type AIConf struct {
	Bin     string        `json:",default=claude"`
	BaseURL string        `json:",default=https://api.deepseek.com/anthropic"`
	Model   string        `json:",default=deepseek-flash"`
	Timeout time.Duration `json:",default=30m"`
	// 每次执行最多使用的 token（只计非缓存的输入和输出），达到后暂停等用户决定；0 表示不限制
	MaxTokens int64 `json:",default=1000000,range=[0:]"`
	// 单个 AI 会话的上下文上限（token），达到后自动新开会话；0 表示不限制
	ContextLimit int64 `json:",default=120000,range=[0:]"`
}

type WorkerConf struct {
	Concurrency  int           `json:",default=4,range=[1:16]"`
	CloneTimeout time.Duration `json:",default=30m"`
	CheckTimeout time.Duration `json:",default=15m"` // 单条检查命令、等待 CI 的超时时间
	PollInterval time.Duration `json:",default=10s"` // 等待 CI 时的查询间隔
}

// LoadDotEnv 读取 .env 文件中的 KEY=VALUE 到环境变量，已设置的环境变量不覆盖。
// 文件不存在时忽略，因此不配置 .env 也可以正常启动。
func LoadDotEnv(paths ...string) {
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, val, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
			val = strings.TrimSpace(val)
			if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
			if key == "" {
				continue
			}
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, val)
			}
		}
	}
}

// ResolveDataDir 返回运行数据目录的绝对路径。
func (c Config) ResolveDataDir() (string, error) {
	if c.DataDir != "" {
		return filepath.Abs(c.DataDir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ai-code-workflow"), nil
}
