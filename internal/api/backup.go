package api

import (
	"bytes"
	"net/http"
	"strconv"
	"time"
)

// maxBackupUpload 限制导入上传大小，防止内存耗尽（备份本是小文件）。
const maxBackupUpload = 50 << 20 // 50 MiB

// handleExportBackup 流式返回包含配置 + SSH 私钥的 zip 备份。
// 先缓冲再下发，避免写到一半出错却已发送 200。
func (s *Server) handleExportBackup(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := s.store.WriteBackup(&buf); err != nil {
		writeErr(w, http.StatusInternalServerError, "生成备份失败: "+err.Error())
		return
	}
	name := "portkey-backup-" + time.Now().Format("20060102-150405") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	_, _ = w.Write(buf.Bytes())
}

// handleImportBackup 接收 multipart 上传的 zip 并覆盖式还原，返回各类条目计数。
func (s *Server) handleImportBackup(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUpload)
	if err := r.ParseMultipartForm(maxBackupUpload); err != nil {
		writeErr(w, http.StatusBadRequest, "上传解析失败（文件过大或格式错误）")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "缺少上传文件字段 file")
		return
	}
	defer file.Close()

	sum, err := s.store.ImportBackup(file)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}
