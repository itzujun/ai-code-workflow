package pipeline

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

var (
	headings = map[string][]string{
		store.DocPRD: {"背景与目标", "用户与场景", "功能需求", "交互与异常", "非功能需求", "不包含范围", "验收标准"},
		store.DocTD: {"现状分析", "总体方案", "涉及仓库与模块", "接口设计", "数据模型与迁移", "关键流程",
			"异常处理与安全", "测试方案", "任务拆分", "风险与回滚"},
	}
	headingRe = regexp.MustCompile(`(?m)^##\s+(?:[\d.、一二三四五六七八九十]+\s*)?(.+?)\s*$`)
	frRe      = regexp.MustCompile(`\bFR-\d+\b`)
	acRe      = regexp.MustCompile(`\bAC-\d+\b`)
	tcRe      = regexp.MustCompile(`^TC-\d+$`)
)

const maxDocumentLen = 200_000

// ValidateDocument 检查文档是否包含固定章节，PRD 还须包含 FR 和 AC 编号。
func ValidateDocument(docType, content string) error {
	if len(content) > maxDocumentLen || strings.ContainsRune(content, 0) {
		return errors.New("文档过长或包含无效字符")
	}
	var found, missing []string
	for _, m := range headingRe.FindAllStringSubmatch(content, -1) {
		found = append(found, m[1])
	}
	for _, h := range headings[docType] {
		if !slices.Contains(found, h) {
			missing = append(missing, h)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("文档缺少二级标题：%s", strings.Join(missing, "、"))
	}
	if docType == store.DocPRD {
		if !frRe.MatchString(section(content, "功能需求")) {
			return errors.New("“功能需求”中没有 FR-1 形式的编号")
		}
		if len(acceptanceCodes(content)) == 0 {
			return errors.New("“验收标准”中没有 AC-1 形式的编号")
		}
	}
	return nil
}

func validateTestCases(prd string, cases []store.TestCase) error {
	known, covered := acceptanceCodes(prd), map[string]bool{}
	seen := map[string]bool{}
	for _, c := range cases {
		if !tcRe.MatchString(c.Code) || seen[c.Code] {
			return fmt.Errorf("用例编号无效或重复：%q", c.Code)
		}
		seen[c.Code] = true
		if strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.Expected) == "" || len(c.Steps) == 0 || len(c.AcCodes) == 0 {
			return fmt.Errorf("%s 缺少标题、步骤、预期结果或对应的验收标准", c.Code)
		}
		if !slices.Contains([]string{"P0", "P1", "P2"}, c.Priority) || !slices.Contains([]string{"auto", "manual"}, c.Kind) {
			return fmt.Errorf("%s 的优先级或类型无效", c.Code)
		}
		for _, ac := range c.AcCodes {
			if !slices.Contains(known, ac) {
				return fmt.Errorf("%s 引用了不存在的验收标准 %s", c.Code, ac)
			}
			covered[ac] = true
		}
	}
	var missing []string
	for _, ac := range known {
		if !covered[ac] {
			missing = append(missing, ac)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("以下验收标准没有自测用例：%s", strings.Join(missing, "、"))
	}
	return nil
}

func acceptanceCodes(prd string) []string {
	codes := acRe.FindAllString(section(prd, "验收标准"), -1)
	slices.Sort(codes)
	return slices.Compact(codes)
}

// section 返回指定二级标题下的内容。
func section(content, heading string) string {
	locs := headingRe.FindAllStringSubmatchIndex(content, -1)
	for i, loc := range locs {
		if content[loc[2]:loc[3]] != heading {
			continue
		}
		end := len(content)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		return content[loc[1]:end]
	}
	return ""
}
