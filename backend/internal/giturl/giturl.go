// Package giturl 校验 GitHub 仓库地址，并生成用于去重的规范形式。
package giturl

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	ErrInvalid     = errors.New("仓库地址无效，请使用 https://github.com/用户/仓库 或 git@github.com:用户/仓库.git")
	ErrCredentials = errors.New("仓库地址不能包含用户名、密码或 token，请使用本机的 git 登录")
	ErrHost        = errors.New("目前只支持 github.com 的仓库")

	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	nameRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// Repo 是解析后的地址。Canonical 形如 github.com/owner/name，全部小写。
type Repo struct {
	URL       string
	Canonical string
}

func Parse(raw string) (Repo, error) {
	raw = strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(raw, "git@"); ok {
		host, path, ok := strings.Cut(rest, ":")
		if !ok {
			return Repo{}, ErrInvalid
		}
		return build(host, path, true)
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return Repo{}, ErrInvalid
	}
	switch u.Scheme {
	case "https":
		if u.User != nil {
			return Repo{}, ErrCredentials
		}
		return build(u.Host, u.Path, false)
	case "ssh":
		if _, hasPassword := u.User.Password(); hasPassword {
			return Repo{}, ErrCredentials
		}
		if u.User.Username() != "git" {
			return Repo{}, ErrInvalid
		}
		return build(u.Host, u.Path, true)
	default:
		return Repo{}, ErrInvalid
	}
}

func build(host, path string, ssh bool) (Repo, error) {
	if !strings.EqualFold(host, "github.com") {
		return Repo{}, ErrHost
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	owner, name, ok := strings.Cut(path, "/")
	if !ok || !ownerRe.MatchString(owner) || !nameRe.MatchString(name) || name == "." || name == ".." {
		return Repo{}, ErrInvalid
	}
	r := Repo{Canonical: strings.ToLower("github.com/" + owner + "/" + name)}
	if ssh {
		r.URL = "git@github.com:" + owner + "/" + name + ".git"
	} else {
		r.URL = "https://github.com/" + owner + "/" + name + ".git"
	}
	return r, nil
}
