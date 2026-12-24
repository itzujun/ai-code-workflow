// Package detect 按仓库根目录的文件给出检查命令建议。
package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Commands struct{ Format, Build, Lint, Test, Scan string }

func Suggest(dir string) Commands {
	if exists(dir, "go.mod") {
		return Commands{"go mod tidy && gofmt -w .", "go build ./...", "go vet ./...", "go test ./...", "govulncheck ./..."}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return Commands{}
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return Commands{}
	}

	pm, format, install, scan := "npm", "npm install", "npm ci", "npm audit --omit=dev"
	switch {
	case exists(dir, "pnpm-lock.yaml"):
		pm, format, install, scan = "pnpm", "pnpm install --no-frozen-lockfile", "pnpm install --frozen-lockfile", "pnpm audit --prod"
	case exists(dir, "yarn.lock"):
		pm, format, install, scan = "yarn", "yarn install", "yarn install --frozen-lockfile", "yarn audit --groups dependencies"
	}
	script := func(name string) string {
		if pkg.Scripts[name] == "" {
			return ""
		}
		return pm + " run " + name
	}
	// 新建的 worktree 没有依赖，因此编译命令先安装依赖。
	c := Commands{Format: format, Build: install, Lint: script("lint"), Test: script("test"), Scan: scan}
	if b := script("build"); b != "" {
		c.Build += " && " + b
	}
	return c
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}
