// internal/store/backup_test.go
package store

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// 往返：导出含配置 + 密钥的备份，导入到全新目录后内容一致；
// logs/ 不应进入备份。
func TestBackupRoundTrip(t *testing.T) {
	src := New(t.TempDir())
	if err := src.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveServers([]Server{{ID: "srv-1", Name: "甲", Host: "1.1.1.1"}}); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveRepos([]Repo{{ID: "repo-1", Name: "r"}}); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveProjects([]Project{{ID: "proj-1", Name: "p"}}); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveTemplates([]Template{{ID: "tpl-user", Name: "自定义"}}); err != nil {
		t.Fatal(err)
	}
	// 一个 SSH 私钥与一个部署日志（日志不应被备份）。
	if err := os.WriteFile(filepath.Join(src.KeysDir(), "srv-1.pem"), []byte("PRIVATE-KEY"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src.LogsDir(), "proj-1", "x.log"), []byte("log"), 0o644); err == nil {
		t.Fatal("logs/proj-1 目录不存在应失败（先建目录）")
	}
	_ = os.MkdirAll(filepath.Join(src.LogsDir(), "proj-1"), 0o755)
	_ = os.WriteFile(filepath.Join(src.LogsDir(), "proj-1", "x.log"), []byte("log"), 0o644)

	var buf bytes.Buffer
	if err := src.WriteBackup(&buf); err != nil {
		t.Fatalf("WriteBackup: %v", err)
	}

	// 导入到全新目录。
	dst := New(t.TempDir())
	if err := dst.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	sum, err := dst.ImportBackup(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	if sum.Servers != 1 || sum.Repos != 1 || sum.Projects != 1 {
		t.Errorf("摘要计数错误: %+v", sum)
	}

	if got, _ := dst.Server("srv-1"); got == nil || got.Name != "甲" {
		t.Errorf("服务器未还原: %+v", got)
	}
	if got, _ := dst.Repo("repo-1"); got == nil {
		t.Error("仓库未还原")
	}
	if got, _ := dst.Project("proj-1"); got == nil {
		t.Error("项目未还原")
	}
	key, err := os.ReadFile(filepath.Join(dst.KeysDir(), "srv-1.pem"))
	if err != nil || string(key) != "PRIVATE-KEY" {
		t.Errorf("密钥未还原: %v / %q", err, key)
	}
	// 私钥权限应为 0600。
	if fi, err := os.Stat(filepath.Join(dst.KeysDir(), "srv-1.pem")); err == nil {
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("密钥权限应 0600，得 %o", fi.Mode().Perm())
		}
	}
	// 日志不应被还原。
	if _, err := os.Stat(filepath.Join(dst.LogsDir(), "proj-1", "x.log")); !os.IsNotExist(err) {
		t.Error("logs/ 不应进入备份")
	}
}

// zip-slip 防护：含 ../ 路径穿越的条目必须被拒绝，且不写出目录外。
func TestImportBackupRejectsZipSlip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("../evil.toml")
	_, _ = f.Write([]byte("pwned"))
	_ = zw.Close()

	dst := New(t.TempDir())
	_ = dst.EnsureLayout()
	if _, err := dst.ImportBackup(bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatal("应拒绝路径穿越条目")
	}
	parent := filepath.Dir(dst.dataDir)
	if _, err := os.Stat(filepath.Join(parent, "evil.toml")); !os.IsNotExist(err) {
		t.Fatal("路径穿越文件被写出！")
	}
}

// 未知文件名的条目应被忽略（只接受白名单 + keys/ 下条目）。
func TestImportBackupIgnoresUnknownEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("portkey.toml") // 实例级配置不在白名单
	_, _ = f.Write([]byte("password = \"hacked\"\n"))
	_ = zw.Close()

	dst := New(t.TempDir())
	_ = dst.EnsureLayout()
	if _, err := dst.ImportBackup(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatalf("含未知条目不应报错，应忽略: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst.dataDir, "portkey.toml")); !os.IsNotExist(err) {
		t.Error("portkey.toml 不在白名单，不应写入 data 目录")
	}
}
