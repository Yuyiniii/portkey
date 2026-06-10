// Package webui 把构建后的 Vue 前端静态文件嵌入二进制。
// 该文件位于 web/ 下，以便 go:embed 直接引用同目录的 dist 产物。
// 构建顺序：先 `cd web && npm run build` 生成 dist，再 `go build`。
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS 返回 dist 子目录的文件系统（根为前端构建产物）。
func FS() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
