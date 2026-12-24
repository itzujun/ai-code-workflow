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
}

type WorkerConf struct {
	Concurrency  int           `json:",default=2,range=[1:16]"`
	CloneTimeout time.Duration `json:",default=30m"`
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
