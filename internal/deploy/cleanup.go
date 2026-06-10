package deploy

import (
	"os"
	"path/filepath"
	"time"
)

// cleanup 按 keepDays（保留天数）和 keepCount（每项目最多条数）清理日志。
// 同步更新 history.toml，删除被淘汰记录对应的 .log 文件。
func (e *Engine) cleanup(pid string) {
	recs, err := e.History(pid)
	if err != nil {
		return
	}
	// History 已按时间倒序。
	var keep []Record
	cutoff := time.Now().AddDate(0, 0, -e.keepDays)
	for i, r := range recs {
		drop := false
		if e.keepCount > 0 && i >= e.keepCount {
			drop = true
		}
		if e.keepDays > 0 {
			if t, err := time.Parse("20060102_150405", r.Time); err == nil && t.Before(cutoff) {
				drop = true
			}
		}
		if drop {
			_ = os.Remove(filepath.Join(e.projectLogDir(pid), r.LogFile))
			continue
		}
		keep = append(keep, r)
	}
	if len(keep) != len(recs) {
		e.rewriteHistory(pid, keep)
	}
}
