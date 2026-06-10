package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"testing"
)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyGitHub(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main"}`)
	r := httptest.NewRequest("POST", "/webhook/p/s", nil)
	r.Header.Set("X-Hub-Signature-256", "sha256="+sign("sec", body))
	if !Verify("github", "sec", r, body) {
		t.Error("合法 GitHub 签名应通过")
	}
	r.Header.Set("X-Hub-Signature-256", "sha256="+sign("wrong", body))
	if Verify("github", "sec", r, body) {
		t.Error("错误签名应拒绝")
	}
}

func TestVerifyGitea(t *testing.T) {
	body := []byte(`{}`)
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("X-Gitea-Signature", sign("sec", body)) // Gitea 不带 sha256= 前缀
	if !Verify("gitea", "sec", r, body) {
		t.Error("合法 Gitea 签名应通过")
	}
}

func TestVerifyTokenPlatforms(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("X-Gitlab-Token", "sec")
	if !Verify("gitlab", "sec", r, nil) {
		t.Error("GitLab token 应通过")
	}
	r.Header.Set("X-Gitlab-Token", "bad")
	if Verify("gitlab", "sec", r, nil) {
		t.Error("错误 token 应拒绝")
	}
	r2 := httptest.NewRequest("POST", "/", nil)
	r2.Header.Set("X-Gitee-Token", "sec")
	if !Verify("gitee", "sec", r2, nil) {
		t.Error("Gitee token 应通过")
	}
}

func TestVerifyUnknownPlatform(t *testing.T) {
	if Verify("bitbucket", "sec", httptest.NewRequest("POST", "/", nil), nil) {
		t.Error("未知平台应拒绝")
	}
}

func TestBranch(t *testing.T) {
	if b := Branch([]byte(`{"ref":"refs/heads/develop"}`)); b != "develop" {
		t.Errorf("got %q", b)
	}
	if b := Branch([]byte(`not json`)); b != "" {
		t.Errorf("非法 body 应返回空，got %q", b)
	}
}

func TestVerifyEmptySecret(t *testing.T) {
	// 空 secret + 无 token 头：不得因空串==空串而放行。
	r := httptest.NewRequest("POST", "/", nil)
	if Verify("gitlab", "", r, nil) {
		t.Error("空 secret 应一律拒绝")
	}
	if Verify("gitee", "", r, nil) {
		t.Error("空 secret 应一律拒绝")
	}
}

func TestVerifyGiteeWrongToken(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("X-Gitee-Token", "bad")
	if Verify("gitee", "sec", r, nil) {
		t.Error("错误 Gitee token 应拒绝")
	}
}
