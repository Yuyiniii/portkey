package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"portkey/internal/config"
	"portkey/internal/deploy"
	"portkey/internal/hub"
	"portkey/internal/store"
)

func newBackupServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st := store.New(t.TempDir())
	if err := st.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	eng := deploy.NewEngine(st, hub.New(), 300, 0, 0)
	return NewServer(config.Default(), st, eng), st
}

// 导出 → 导入 往返：导出的 zip 再导入到新实例后实体还原。
func TestBackupExportImportRoundTrip(t *testing.T) {
	src, st := newBackupServer(t)
	if err := st.SaveServers([]store.Server{{ID: "s1", Name: "机器甲"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveProjects([]store.Project{{ID: "p1", Name: "项目甲"}}); err != nil {
		t.Fatal(err)
	}

	// 导出。
	rec := httptest.NewRecorder()
	src.handleExportBackup(rec, httptest.NewRequest("GET", "/api/backup/export", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("导出状态码 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Errorf("Content-Type 应为 application/zip，得 %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd == "" {
		t.Error("缺少 Content-Disposition")
	}
	zipBytes := rec.Body.Bytes()
	if len(zipBytes) == 0 {
		t.Fatal("导出内容为空")
	}

	// 构造 multipart 上传到全新实例并导入。
	dst, _ := newBackupServer(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "backup.zip")
	_, _ = fw.Write(zipBytes)
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/api/backup/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec2 := httptest.NewRecorder()
	dst.handleImportBackup(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("导入状态码 %d，body=%s", rec2.Code, rec2.Body.String())
	}
	var sum store.BackupSummary
	if err := json.Unmarshal(rec2.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if sum.Servers != 1 || sum.Projects != 1 {
		t.Errorf("导入摘要错误: %+v", sum)
	}

	// 验证新实例实体已还原（store 直接读盘）。
	if got, _ := dst.store.Server("s1"); got == nil || got.Name != "机器甲" {
		t.Errorf("服务器未还原: %+v", got)
	}
}

// 上传非 zip 内容应返回 400。
func TestBackupImportRejectsNonZip(t *testing.T) {
	dst, _ := newBackupServer(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "x.zip")
	_, _ = fw.Write([]byte("this is not a zip"))
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/api/backup/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	dst.handleImportBackup(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非 zip 应返回 400，得 %d", rec.Code)
	}
}
