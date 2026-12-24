package config

import (
	"os"
	"path/filepath"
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
	// 每次执行最多使用的 token（包含缓存命中），达到后暂停等用户决定；0 表示不限制
	MaxTokens int64 `json:",default=5000000,range=[0:]"`
}

type WorkerConf struct {
	Concurrency  int           `json:",default=4,range=[1:16]"`
	CloneTimeout time.Duration `json:",default=30m"`
	CheckTimeout time.Duration `json:",default=15m"` // 单条检查命令、等待 CI 的超时时间
	PollInterval time.Duration `json:",default=10s"` // 等待 CI 时的查询间隔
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
