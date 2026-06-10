// internal/deploy/history_test.go
package deploy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"portkey/internal/hub"
	"portkey/internal/store"
)

func newHistEngine(t *testing.T, keepDays, keepCount int) *Engine {
	t.Helper()
	st := store.New(t.TempDir())
	if err := st.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	return NewEngine(st, hub.New(), 300, keepDays, keepCount)
}

func TestHistoryNewestFirstAndRecentCommits(t *testing.T) {
	e := newHistEngine(t, 0, 0)
	_ = e.appendRecord("p1", Record{Time: "20260101_000000", Status: "success", Commit: "aaa"})
	_ = e.appendRecord("p1", Record{Time: "20260102_000000", Status: "failed", Commit: "bbb"})
	_ = e.appendRecord("p1", Record{Time: "20260103_000000", Status: "success", Commit: "ccc"})

	recs, err := e.History("p1")
	if err != nil || len(recs) != 3 {
		t.Fatalf("history: %v %v", recs, err)
	}
	if recs[0].Time != "20260103_000000" {
		t.Errorf("应按时间倒序: %+v", recs)
	}
	commits := e.RecentCommits("p1")
	if len(commits) != 2 || commits[0] != "ccc" || commits[1] != "aaa" {
		t.Errorf("RecentCommits 应只含 success: %v", commits)
	}
}

func TestCleanupByCount(t *testing.T) {
	e := newHistEngine(t, 0, 2) // 每项目最多 2 条
	dir := e.projectLogDir("p1")
	_ = os.MkdirAll(dir, 0o755)
	for _, ts := range []string{"20260101_000000", "20260102_000000", "20260103_000000"} {
		_ = os.WriteFile(filepath.Join(dir, ts+".log"), []byte("x"), 0o644)
		_ = e.appendRecord("p1", Record{Time: ts, Status: "success", LogFile: ts + ".log"})
	}
	e.cleanup("p1")
	recs, _ := e.History("p1")
	if len(recs) != 2 {
		t.Fatalf("应只保留 2 条，得到 %d", len(recs))
	}
	if _, err := os.Stat(filepath.Join(dir, "20260101_000000.log")); !os.IsNotExist(err) {
		t.Error("被淘汰记录的日志文件应被删除")
	}
}

func TestCleanupByDays(t *testing.T) {
	e := newHistEngine(t, 7, 0) // 保留 7 天
	old := time.Now().AddDate(0, 0, -30).Format("20060102_150405")
	fresh := time.Now().Format("20060102_150405")
	_ = e.appendRecord("p1", Record{Time: old, Status: "success", LogFile: old + ".log"})
	_ = e.appendRecord("p1", Record{Time: fresh, Status: "success", LogFile: fresh + ".log"})
	e.cleanup("p1")
	recs, _ := e.History("p1")
	if len(recs) != 1 || recs[0].Time != fresh {
		t.Errorf("30 天前的记录应被清理: %+v", recs)
	}
}

func TestLogContentPathTraversal(t *testing.T) {
	e := newHistEngine(t, 0, 0)
	dir := e.projectLogDir("p1")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "a.log"), []byte("ok"), 0o644)
	if got, err := e.LogContent("p1", "../../p1/a.log"); err != nil || got != "ok" {
		t.Errorf("目录穿越应被压平到 base 名: %q %v", got, err)
	}
}
