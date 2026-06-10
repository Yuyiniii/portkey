package sshx

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// GenerateKeyPair 生成一对 ed25519 密钥，返回 OpenSSH 格式私钥 PEM
// 与可写入 authorized_keys 的公钥行（已去除尾部换行）。
func GenerateKeyPair() (privPEM []byte, authLine string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "portkey")
	if err != nil {
		return nil, "", err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, "", err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	return pem.EncodeToMemory(block), line + " portkey", nil
}

// InstallAuthorizedKey 把公钥行追加到远端 ~/.ssh/authorized_keys（去重），
// 并修正 .ssh 目录与文件权限。用于「密码认证后自动保存密钥」。
func (c *Client) InstallAuthorizedKey(authLine string) error {
	// authLine 为 base64 + 注释，不含单引号，单引号包裹安全。
	cmd := fmt.Sprintf(
		"mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && "+
			"chmod 600 ~/.ssh/authorized_keys && "+
			"grep -qxF '%s' ~/.ssh/authorized_keys || echo '%s' >> ~/.ssh/authorized_keys",
		authLine, authLine,
	)
	out, err := c.Exec(cmd)
	if err != nil {
		return fmt.Errorf("写入 authorized_keys 失败: %v (%s)", err, strings.TrimSpace(out))
	}
	return nil
}
