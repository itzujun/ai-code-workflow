// Package forge 通过 gh 命令操作 GitHub 的 PR，使用本机的 GitHub 登录。
package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
)

type Check struct {
	Name  string
	State string // passed、pending 或 failed
}

type PR struct {
	Number    int64
	URL       string
	State     string // OPEN、CLOSED 或 MERGED
	HeadSha   string
	Base      string // 目标分支
	Mergeable string // MERGEABLE、CONFLICTING 或 UNKNOWN
	MergeSha  string
	Checks    []Check
}

// Forge 是代码托管平台。repo 的格式为 github.com/owner/name。
type Forge interface {
	// FindPR 返回从 head 到 base 的未关闭的 PR，没有时返回 nil。
	FindPR(ctx context.Context, repo, head, base string) (*PR, error)
	CreatePR(ctx context.Context, repo, head, base, title, body string) error
	UpdatePR(ctx context.Context, repo string, number int64, base, body string) error
	GetPR(ctx context.Context, repo string, number int64) (*PR, error)
	// Merge 以 squash 方式合并，仅当 PR 的最新提交是 sha 时执行。
	Merge(ctx context.Context, repo string, number int64, sha, title string) error
}

type GitHub struct{ Bin string }

const fields = "number,url,state,headRefOid,baseRefName,mergeable,mergeCommit,statusCheckRollup"

type ghPR struct {
	Number      int64  `json:"number"`
	URL         string `json:"url"`
	State       string `json:"state"`
	HeadRefOid  string `json:"headRefOid"`
	BaseRefName string `json:"baseRefName"`
	Mergeable   string `json:"mergeable"`
	MergeCommit *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
	// CheckRun 使用 name/status/conclusion，StatusContext 使用 context/state
	Rollup []struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		Context    string `json:"context"`
		State      string `json:"state"`
	} `json:"statusCheckRollup"`
}

func (p ghPR) convert() *PR {
	pr := &PR{Number: p.Number, URL: p.URL, State: p.State, HeadSha: p.HeadRefOid, Base: p.BaseRefName, Mergeable: p.Mergeable}
	if p.MergeCommit != nil {
		pr.MergeSha = p.MergeCommit.Oid
	}
	for _, c := range p.Rollup {
		name, state := c.Name, "failed"
		if c.Context != "" {
			name = c.Context
			switch c.State {
			case "SUCCESS":
				state = "passed"
			case "PENDING", "EXPECTED":
				state = "pending"
			}
		} else if c.Status != "COMPLETED" {
			state = "pending"
		} else if c.Conclusion == "SUCCESS" || c.Conclusion == "NEUTRAL" || c.Conclusion == "SKIPPED" {
			state = "passed"
		}
		pr.Checks = append(pr.Checks, Check{Name: name, State: state})
	}
	return pr
}

func (g GitHub) FindPR(ctx context.Context, repo, head, base string) (*PR, error) {
	out, err := g.run(ctx, "", "pr", "list", "-R", repo, "--state", "open", "--head", head, "--base", base, "--json", fields)
	if err != nil {
		return nil, err
	}
	var list []ghPR
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list[0].convert(), nil
}

func (g GitHub) CreatePR(ctx context.Context, repo, head, base, title, body string) error {
	_, err := g.run(ctx, body, "pr", "create", "-R", repo, "--head", head, "--base", base, "--title", title, "--body-file", "-")
	return err
}

func (g GitHub) UpdatePR(ctx context.Context, repo string, number int64, base, body string) error {
	path := fmt.Sprintf("repos/%s/pulls/%d", strings.TrimPrefix(repo, "github.com/"), number)
	_, err := g.run(ctx, body, "api", "-X", "PATCH", path, "-f", "base="+base, "-F", "body=@-", "--silent")
	return err
}

func (g GitHub) GetPR(ctx context.Context, repo string, number int64) (*PR, error) {
	out, err := g.run(ctx, "", "pr", "view", strconv.FormatInt(number, 10), "-R", repo, "--json", fields)
	if err != nil {
		return nil, err
	}
	var p ghPR
	if err := json.Unmarshal(out, &p); err != nil {
		return nil, err
	}
	return p.convert(), nil
}

func (g GitHub) Merge(ctx context.Context, repo string, number int64, sha, title string) error {
	_, err := g.run(ctx, "", "pr", "merge", strconv.FormatInt(number, 10), "-R", repo, "--squash",
		"--match-head-commit", sha, "--subject", fmt.Sprintf("%s (#%d)", title, number))
	return err
}

func (g GitHub) run(ctx context.Context, stdin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, g.Bin, args...)
	cmd.Dir = os.TempDir() // 不受当前目录所在仓库影响
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1")
	cmd.Stdin = strings.NewReader(stdin)
	proc.KillGroupOnCancel(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("没有找到 gh 命令，请安装 GitHub CLI 并执行 gh auth login")
		}
		msg := strings.TrimSpace(gitops.Redact(stderr.String()))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("GitHub 操作失败：%s", msg)
	}
	return stdout.Bytes(), nil
}
