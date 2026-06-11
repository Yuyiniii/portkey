// internal/store/backup.go
//
// 数据备份导出/导入：把实体配置（servers/repos/projects/templates）与 SSH 私钥
// 打包为 zip。部署日志（logs/）与实例级配置（portkey.toml，不在 dataDir 内）一律
// 不纳入。导入采用覆盖式：解析后经现有 Save* 落盘（校验格式 + 复用锁 + 原子写）。
package store

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// backupTOMLFiles 是纳入备份的实体配置文件（相对 dataDir）。
var backupTOMLFiles = []string{"servers.toml", "repos.toml", "projects.toml", "templates.toml"}

// BackupSummary 汇报导入还原的各类条目数。
type BackupSummary struct {
	Servers   int `json:"servers"`
	Repos     int `json:"repos"`
	Projects  int `json:"projects"`
	Templates int `json:"templates"`
	Keys      int `json:"keys"`
}

// WriteBackup 把白名单配置文件与 keys/ 下私钥写成 zip 到 w。
func (s *Store) WriteBackup(w io.Writer) error {
	zw := zip.NewWriter(w)
	defer zw.Close()

	for _, name := range backupTOMLFiles {
		if err := addFileToZip(zw, s.path(name), name); err != nil {
			return err
		}
	}

	// keys/ 下所有私钥。
	entries, err := os.ReadDir(s.KeysDir())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := addFileToZip(zw, filepath.Join(s.KeysDir(), e.Name()), "keys/"+e.Name()); err != nil {
			return err
		}
	}
	return nil
}

// addFileToZip 把 srcPath 以 zipName 写入；文件不存在则跳过（非错误）。
func addFileToZip(zw *zip.Writer, srcPath, zipName string) error {
	data, err := os.ReadFile(srcPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	f, err := zw.Create(zipName)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

// ImportBackup 读取 zip 并覆盖式还原。未知文件名忽略；路径穿越条目报错。
func (s *Store) ImportBackup(r io.Reader) (*BackupSummary, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("不是有效的 zip 备份: %w", err)
	}

	if err := s.EnsureLayout(); err != nil {
		return nil, err
	}

	var sum BackupSummary
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue // 目录条目
		}
		// 防 zip-slip：清理后若逃逸或为绝对路径，拒绝整个导入。
		clean := path.Clean(f.Name)
		if strings.HasPrefix(clean, "..") || strings.HasPrefix(clean, "/") || filepath.IsAbs(clean) {
			return nil, fmt.Errorf("备份含非法路径: %s", f.Name)
		}

		switch {
		case isBackupTOML(clean):
			n, err := s.importTOML(clean, f)
			if err != nil {
				return nil, err
			}
			switch clean {
			case "servers.toml":
				sum.Servers = n
			case "repos.toml":
				sum.Repos = n
			case "projects.toml":
				sum.Projects = n
			case "templates.toml":
				sum.Templates = n
			}
		case strings.HasPrefix(clean, "keys/"):
			if err := s.importKey(clean, f); err != nil {
				return nil, err
			}
			sum.Keys++
		default:
			// 未知条目（如 portkey.toml）：忽略，不写入。
		}
	}

	// 导入的 templates.toml 可能缺少新内置模板，补齐。
	if err := s.EnsureBuiltinTemplates(); err != nil {
		return nil, err
	}
	return &sum, nil
}

func isBackupTOML(name string) bool {
	for _, n := range backupTOMLFiles {
		if name == n {
			return true
		}
	}
	return false
}

// importTOML 解析 zip 条目并经对应 Save* 落盘，返回条目数。
func (s *Store) importTOML(name string, f *zip.File) (int, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return 0, err
	}

	switch name {
	case "servers.toml":
		var ff serverFile
		if err := toml.Unmarshal(data, &ff); err != nil {
			return 0, fmt.Errorf("servers.toml 解析失败: %w", err)
		}
		return len(ff.Servers), s.SaveServers(ff.Servers)
	case "repos.toml":
		var ff repoFile
		if err := toml.Unmarshal(data, &ff); err != nil {
			return 0, fmt.Errorf("repos.toml 解析失败: %w", err)
		}
		return len(ff.Repos), s.SaveRepos(ff.Repos)
	case "projects.toml":
		var ff projectFile
		if err := toml.Unmarshal(data, &ff); err != nil {
			return 0, fmt.Errorf("projects.toml 解析失败: %w", err)
		}
		return len(ff.Projects), s.SaveProjects(ff.Projects)
	case "templates.toml":
		var ff templateFile
		if err := toml.Unmarshal(data, &ff); err != nil {
			return 0, fmt.Errorf("templates.toml 解析失败: %w", err)
		}
		return len(ff.Templates), s.SaveTemplates(ff.Templates)
	}
	return 0, nil
}

// importKey 把 keys/ 下条目写入 KeysDir，权限 0600。
func (s *Store) importKey(name string, f *zip.File) error {
	if err := os.MkdirAll(s.KeysDir(), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return err
	}
	// 只取基名，杜绝 keys/ 内再套子路径。
	dst := filepath.Join(s.KeysDir(), filepath.Base(name))
	return os.WriteFile(dst, data, 0o600)
}
