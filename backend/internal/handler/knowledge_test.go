package handler_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

func (c *client) knowledge() types.KnowledgeResp {
	c.t.Helper()
	var k types.KnowledgeResp
	if code := c.call("GET", "/api/repos/1/knowledge", "", &k); code != 200 {
		c.t.Fatalf("knowledge: %d", code)
	}
	return k
}

func (c *client) waitKnowledge(status string) types.KnowledgeResp {
	c.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if k := c.knowledge(); k.Job.Status == status {
			return k
		}
	}
	c.t.Fatalf("knowledge job did not become %s: %+v", status, c.knowledge().Job)
	return types.KnowledgeResp{}
}

const page = `{"content":"## 说明\n正文","sources":["main.go","made-up.go","../../etc/hosts"]}`

func TestKnowledge(t *testing.T) {
	api, f, _ := setupRequirement(t)
	if k := api.knowledge(); k.Job != nil || len(k.Items) != 6 || k.Items[0].Id != 0 || k.CurrentSha == "" {
		t.Fatalf("unexpected empty knowledge %+v", k)
	}

	// 第一次：没有真实来源的结果会重试；第三个主题失败，已完成的保留
	f.push(`{"content":"x","sources":["made-up.go"]}`, page, page, errors.New("network down"))
	api.want(200, "POST", "/api/repos/1/knowledge/generate", "")
	k := api.waitKnowledge("failed")
	if len(k.Usage) != 1 || k.Usage[0].Calls != 4 || k.Usage[0].Partial { // 失败的调用也计入
		t.Fatalf("usage %+v", k.Usage)
	}
	if !strings.Contains(k.Job.Error, "network down") || k.Items[1].Id == 0 || k.Items[2].Id != 0 {
		t.Fatalf("unexpected partial result %+v", k)
	}
	if s := k.Items[0].Sources; len(s) != 1 || s[0] != "main.go" || k.Items[0].CommitSha != k.CurrentSha {
		t.Fatalf("unexpected sources %+v", k.Items[0])
	}

	// 继续时只生成剩下的 4 个
	calls := f.count()
	f.push(page, page, page, page)
	api.want(200, "POST", "/api/repos/1/knowledge/generate", "")
	if k = api.waitKnowledge("succeeded"); f.count()-calls != 4 || k.Items[5].Id == 0 {
		t.Fatalf("AI calls %d, %+v", f.count()-calls, k.Items[5])
	}

	// 人工编辑
	edit := func(base int64, text string) string { return body(map[string]any{"base_id": base, "content": text}) }
	api.want(400, "PUT", "/api/repos/1/knowledge/overview", edit(k.Items[0].Id, " "))
	api.want(404, "PUT", "/api/repos/1/knowledge/api", edit(k.Items[0].Id, "x"))
	api.want(200, "PUT", "/api/repos/1/knowledge/overview", edit(k.Items[0].Id, "人工补充的内容"))
	api.want(409, "PUT", "/api/repos/1/knowledge/overview", edit(k.Items[0].Id, "旧版本"))

	// 生成需求时会参考知识库
	f.push(result(prdDoc, nil))
	api.want(200, "POST", "/api/requirements", newReq)
	api.waitJob("succeeded")
	if !strings.Contains(f.last().Prompt, "人工补充的内容") {
		t.Fatal("knowledge was not passed to the AI")
	}

	// 停止
	api.want(200, "POST", "/api/repos/1/knowledge/generate", "")
	api.want(409, "POST", "/api/repos/1/knowledge/generate", "")
	for n := f.count(); n == calls+5; n = f.count() {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(f.last().Prompt, "人工补充的内容") {
		t.Fatal("manual edits are not kept when regenerating")
	}
	for deadline := time.Now().Add(5 * time.Second); !api.knowledge().Usage[0].Partial; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("usage is not shown while the AI is running")
		}
	}
	api.want(200, "POST", "/api/repos/1/knowledge/cancel", "")
	select {
	case <-f.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("AI is still running")
	}
	api.want(409, "POST", "/api/repos/1/knowledge/cancel", "")
	if u := api.knowledge().Usage[0]; u.Calls != 9 || u.OutputTokens != 90 { // 过程中和结束时的保存不重复计算
		t.Fatalf("usage after cancel %+v", u)
	}
	if k = api.knowledge(); k.Items[0].Content != "人工补充的内容" {
		t.Fatal("content lost after cancel")
	}
}
