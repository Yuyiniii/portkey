package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"portkey/internal/config"
	"portkey/internal/deploy"
	"portkey/internal/hub"
	"portkey/internal/store"
)

// newStatsServer 构建一个带临时 store 的 api.Server 并植入一条登录态。
func newStatsServer(t *testing.T) (*Server, *deploy.Engine, *store.Store) {
	t.Helper()
	st := store.New(t.TempDir())
	if err := st.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	eng := deploy.NewEngine(st, hub.New(), 300, 0, 0)
	srv := NewServer(config.Default(), st, eng)
	return srv, eng, st
}

func TestHandleDeployStats(t *testing.T) {
	srv, eng, st := newStatsServer(t)
	if err := st.SaveProjects([]store.Project{{ID: "p1", Name: "应用一", Group: "生产"}}); err != nil {
		t.Fatal(err)
	}
	// 通过引擎落 3 条历史：2 成功 1 失败。
	// 直接写 history.toml（引擎 appendRecord 非导出），engine.History 会读到。
	logDir := st.LogsDir() + "/p1"
	_ = eng
	writeHistory(t, logDir, `
[[record]]
time = "20260101_000000"
status = "success"
duration = 10.0
[[record]]
time = "20260102_000000"
status = "failed"
duration = 4.0
[[record]]
time = "20260103_000000"
status = "success"
duration = 6.0
`)

	req := httptest.NewRequest("GET", "/api/stats/deploys", nil)
	rec := httptest.NewRecorder()
	srv.handleDeployStats(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d", rec.Code)
	}
	var resp struct {
		Projects []projectStat `json:"projects"`
		Summary  struct {
			TotalDeploys int     `json:"total_deploys"`
			SuccessRate  float64 `json:"success_rate"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Projects) != 1 {
		t.Fatalf("应有 1 个项目统计，得 %d", len(resp.Projects))
	}
	ps := resp.Projects[0]
	if ps.Total != 3 || ps.Success != 2 {
		t.Errorf("总数/成功数错误: %+v", ps)
	}
	if ps.LastStatus != "success" || ps.LastTime != "20260103_000000" {
		t.Errorf("最近状态错误: %+v", ps)
	}
	if ps.SuccessRate < 66 || ps.SuccessRate > 67 {
		t.Errorf("成功率应约 66.7，得 %v", ps.SuccessRate)
	}
	// 平均耗时 = (10+4+6)/3 ≈ 6.67
	if ps.AvgDuration < 6.6 || ps.AvgDuration > 6.7 {
		t.Errorf("平均耗时应约 6.67，得 %v", ps.AvgDuration)
	}
	if resp.Summary.TotalDeploys != 3 {
		t.Errorf("汇总总数错误: %d", resp.Summary.TotalDeploys)
	}
}

func TestHandleDeployStatsEmpty(t *testing.T) {
	srv, _, _ := newStatsServer(t)
	req := httptest.NewRequest("GET", "/api/stats/deploys", nil)
	rec := httptest.NewRecorder()
	srv.handleDeployStats(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d", rec.Code)
	}
	var resp struct {
		Projects []projectStat `json:"projects"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Projects) != 0 {
		t.Errorf("无项目时应返回空数组，得 %d", len(resp.Projects))
	}
}

func writeHistory(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/history.toml", []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
