package deploy

import (
	"strings"
	"testing"

	"portkey/internal/store"
)

func TestResolveBranch(t *testing.T) {
	cases := []struct{ proj, repo, want string }{
		{"develop", "main", "develop"},
		{"", "release", "release"},
		{"", "", "main"},
	}
	for _, c := range cases {
		if got := resolveBranch(c.proj, c.repo); got != c.want {
			t.Errorf("resolveBranch(%q,%q)=%q want %q", c.proj, c.repo, got, c.want)
		}
	}
}

func TestAuthURL(t *testing.T) {
	cases := []struct {
		name string
		repo store.Repo
		want string
	}{
		{"github token", store.Repo{Platform: "github", URL: "https://github.com/u/r.git", Auth: "token", Token: "T1"},
			"https://x-access-token:T1@github.com/u/r.git"},
		{"gitlab token", store.Repo{Platform: "gitlab", URL: "https://gitlab.example.com/u/r.git", Auth: "token", Token: "T2"},
			"https://oauth2:T2@gitlab.example.com/u/r.git"},
		{"gitee token", store.Repo{Platform: "gitee", URL: "https://gitee.com/u/r.git", Auth: "token", Token: "T3"},
			"https://oauth2:T3@gitee.com/u/r.git"},
		{"gitea token http", store.Repo{Platform: "gitea", URL: "http://git.lan/u/r.git", Auth: "token", Token: "T4"},
			"http://T4@git.lan/u/r.git"},
		{"ssh 地址不注入", store.Repo{Platform: "github", URL: "git@github.com:u/r.git", Auth: "ssh", Token: ""},
			"git@github.com:u/r.git"},
		{"token 模式但 ssh 地址不注入", store.Repo{Platform: "github", URL: "git@github.com:u/r.git", Auth: "token", Token: "T5"},
			"git@github.com:u/r.git"},
		{"无 token 不注入", store.Repo{Platform: "github", URL: "https://github.com/u/r.git", Auth: "token", Token: ""},
			"https://github.com/u/r.git"},
	}
	for _, c := range cases {
		if got := authURL(c.repo); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestMaskSecret(t *testing.T) {
	if got := maskSecret("clone https://oauth2:SECRET@x.com ok", "SECRET"); strings.Contains(got, "SECRET") {
		t.Errorf("token 未脱敏: %q", got)
	}
	if got := maskSecret("plain line", ""); got != "plain line" {
		t.Errorf("空 token 不应改动: %q", got)
	}
}

func TestSyncCommand(t *testing.T) {
	repo := store.Repo{Platform: "github", URL: "https://github.com/u/r.git", Auth: "token", Token: "TK"}
	cmd := syncCommand("/var/www/app", "develop", repo)

	for _, want := range []string{
		"if [ -d /var/www/app/.git ]",
		"git -C /var/www/app fetch https://x-access-token:TK@github.com/u/r.git develop",
		"git -C /var/www/app checkout -B develop FETCH_HEAD",
		"git clone --branch develop https://x-access-token:TK@github.com/u/r.git /var/www/app",
		"git -C /var/www/app remote set-url origin https://github.com/u/r.git", // token 不落盘
		"StrictHostKeyChecking=accept-new",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("syncCommand 缺少 %q\n完整命令: %s", want, cmd)
		}
	}

	// 公开仓库：无凭据时不应有 remote set-url。
	pub := store.Repo{Platform: "github", URL: "https://github.com/u/r.git"}
	if cmd := syncCommand("/p", "main", pub); strings.Contains(cmd, "set-url") {
		t.Errorf("无凭据不应重置 remote: %s", cmd)
	}

	// ssh 认证：URL 原样使用，且无 set-url。
	sshRepo := store.Repo{Platform: "github", URL: "git@github.com:u/r.git", Auth: "ssh"}
	sshCmd := syncCommand("/p", "main", sshRepo)
	if !strings.Contains(sshCmd, "git -C /p fetch git@github.com:u/r.git main") {
		t.Errorf("ssh 地址应原样使用: %s", sshCmd)
	}
	if strings.Contains(sshCmd, "set-url") {
		t.Errorf("ssh 认证不应重置 remote: %s", sshCmd)
	}
}

func TestRollbackCommand(t *testing.T) {
	cmd := rollbackCommand("/var/www/app", "main", "abc1234")
	if !strings.Contains(cmd, "git -C /var/www/app checkout -B main abc1234") {
		t.Errorf("回滚命令错误: %s", cmd)
	}
}
