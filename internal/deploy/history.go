package deploy

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"

	"github.com/BurntSushi/toml"
)

// Record 是一次部署的历史元数据，存于 logs/{project-id}/history.toml。
type Record struct {
	Time      string  `toml:"time" json:"time"`         // 20260528_143022
	Trigger   string  `toml:"trigger" json:"trigger"`   // manual | webhook | rollback
	Status    string  `toml:"status" json:"status"`     // success | failed | canceled
	Duration  float64 `toml:"duration" json:"duration"` // 秒
	Commit    string  `toml:"commit" json:"commit"`
	CommitMsg string  `toml:"commit_msg" json:"commit_msg"` // 提交说明（git log -1 %s）
	LogFile   string  `toml:"log_file" json:"log_file"`
}

type historyFile struct {
	Records []Record `toml:"record"`
}

func (e *Engine) projectLogDir(pid string) string {
	return filepath.Join(e.store.LogsDir(), pid)
}

func (e *Engine) historyPath(pid string) string {
	return filepath.Join(e.projectLogDir(pid), "history.toml")
}

// History 返回某项目的部署历史，按时间倒序。
func (e *Engine) History(pid string) ([]Record, error) {
	var f historyFile
	data, err := os.ReadFile(e.historyPath(pid))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	sort.Slice(f.Records, func(i, j int) bool { return f.Records[i].Time > f.Records[j].Time })
	return f.Records, nil
}

// appendRecord 追加一条历史记录，并触发清理。
func (e *Engine) appendRecord(pid string, r Record) error {
	recs, _ := e.History(pid)
	recs = append([]Record{r}, recs...)

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(historyFile{Records: recs}); err != nil {
		return err
	}
	if err := os.MkdirAll(e.projectLogDir(pid), 0o755); err != nil {
		return err
	}
	return os.WriteFile(e.historyPath(pid), buf.Bytes(), 0o644)
}

// rewriteHistory 用给定记录集覆盖 history.toml（清理时调用）。
func (e *Engine) rewriteHistory(pid string, recs []Record) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(historyFile{Records: recs}); err != nil {
		return err
	}
	return os.WriteFile(e.historyPath(pid), buf.Bytes(), 0o644)
}

// RecentCommits 返回最近成功部署的 commit hash（最多 10 个），用于回滚。
func (e *Engine) RecentCommits(pid string) []string {
	recs, _ := e.History(pid)
	var out []string
	for _, r := range recs {
		if r.Status == "success" && r.Commit != "" {
			out = append(out, r.Commit)
			if len(out) >= 10 {
				break
			}
		}
	}
	return out
}

// LogContent 返回指定历史日志文件内容。
func (e *Engine) LogContent(pid, file string) (string, error) {
	// 防目录穿越：只允许 base 名。
	clean := filepath.Base(file)
	data, err := os.ReadFile(filepath.Join(e.projectLogDir(pid), clean))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
