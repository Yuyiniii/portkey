// Package webhook 处理各 Git 平台 push 事件的签名验证与分支解析。
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

// Verify 按平台校验 webhook 请求签名。
//
//	github / gitea  → HMAC-SHA256，头 X-Hub-Signature-256 / X-Gitea-Signature
//	gitlab / gitee  → 明文 token 对比，头 X-Gitlab-Token / X-Gitee-Token
func Verify(platform, secret string, r *http.Request, body []byte) bool {
	// 空 secret 一律拒绝：防止「未配置 secret + 请求无 token 头」时
	// 空串与空串恒定时间比较相等而被误放行。
	if secret == "" {
		return false
	}
	switch platform {
	case "github", "gitea":
		sig := r.Header.Get("X-Hub-Signature-256")
		if sig == "" {
			sig = r.Header.Get("X-Gitea-Signature")
			// Gitea 的 X-Gitea-Signature 不带 sha256= 前缀
			if sig != "" && !strings.HasPrefix(sig, "sha256=") {
				sig = "sha256=" + sig
			}
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		return hmac.Equal([]byte(sig), []byte(expected))
	case "gitlab":
		return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gitlab-Token")), []byte(secret)) == 1
	case "gitee":
		return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gitee-Token")), []byte(secret)) == 1
	}
	return false
}

// Branch 从 push 事件 body 中解析分支名（refs/heads/xxx → xxx）。
// 各平台 push 事件均含顶层 "ref" 字段。
func Branch(body []byte) string {
	var payload struct {
		Ref string `json:"ref"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return strings.TrimPrefix(payload.Ref, "refs/heads/")
}
