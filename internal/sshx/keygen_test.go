package sshx

import (
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestGenerateKeyPairRoundTrip(t *testing.T) {
	priv, authLine, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(priv)
	if err != nil {
		t.Fatalf("私钥解析失败: %v", err)
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authLine)); err != nil {
		t.Fatalf("公钥行解析失败: %v", err)
	}
	t.Logf("私钥类型=%s, 公钥行前缀=%.30s", signer.PublicKey().Type(), authLine)
}
