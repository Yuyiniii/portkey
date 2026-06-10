package api

import (
	"net/http"

	"portkey/internal/deploy"
)

// projectStat 是单个项目的部署统计（基于最近 statsWindow 条历史现算）。
type projectStat struct {
	ProjectID   string  `json:"project_id"`
	Name        string  `json:"name"`
	Group       string  `json:"group"`
	Total       int     `json:"total"`        // 窗口内部署次数
	Success     int     `json:"success"`      // 其中成功次数
	SuccessRate float64 `json:"success_rate"` // 0-100
	AvgDuration float64 `json:"avg_duration"` // 平均耗时（秒）
	LastStatus  string  `json:"last_status"`  // 最近一次状态（success|failed|canceled）
	LastTime    string  `json:"last_time"`
	RunState    string  `json:"run_state"` // 当前部署运行态（idle|waiting|running）
}

const statsWindow = 20 // 每项目统计最近多少次部署

// handleDeployStats 汇总各项目的部署统计。零新增存储——遍历各项目 history 现算。
func (s *Server) handleDeployStats(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.Projects()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	stats := make([]projectStat, 0, len(projects))
	var totalDeploys, totalSuccess int
	for _, p := range projects {
		recs, _ := s.engine.History(p.ID) // 已按时间倒序
		st := projectStat{
			ProjectID: p.ID, Name: p.Name, Group: p.Group,
			RunState: s.engine.Status(p.ID).State,
		}
		if len(recs) > 0 {
			st.LastStatus = recs[0].Status
			st.LastTime = recs[0].Time
		}
		window := recs
		if len(window) > statsWindow {
			window = window[:statsWindow]
		}
		var durSum float64
		for _, rec := range window {
			st.Total++
			durSum += rec.Duration
			if rec.Status == deploy.StateSuccess {
				st.Success++
			}
		}
		if st.Total > 0 {
			st.SuccessRate = float64(st.Success) / float64(st.Total) * 100
			st.AvgDuration = durSum / float64(st.Total)
		}
		totalDeploys += st.Total
		totalSuccess += st.Success
		stats = append(stats, st)
	}

	var overallRate float64
	if totalDeploys > 0 {
		overallRate = float64(totalSuccess) / float64(totalDeploys) * 100
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"projects": stats,
		"summary": map[string]interface{}{
			"total_deploys": totalDeploys,
			"success_rate":  overallRate,
			"window":        statsWindow,
		},
	})
}
