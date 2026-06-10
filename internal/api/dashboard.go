package api

import (
	"net/http"
	"sort"
	"time"

	"portkey/internal/deploy"
)

type activity struct {
	ProjectID   string  `json:"project_id"`
	ProjectName string  `json:"project_name"`
	Trigger     string  `json:"trigger"`
	Time        string  `json:"time"`
	Status      string  `json:"status"`
	Duration    float64 `json:"duration"`
}

// handleDashboard 汇总统计与最近活动。
func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	servers, _ := s.store.Servers()
	repos, _ := s.store.Repos()
	projects, _ := s.store.Projects()

	var recent []activity
	today := time.Now().Format("20060102")
	todayCount, successCount, totalCount := 0, 0, 0

	for _, p := range projects {
		recs, _ := s.engine.History(p.ID)
		for _, rec := range recs {
			recent = append(recent, activity{
				ProjectID: p.ID, ProjectName: p.Name, Trigger: rec.Trigger,
				Time: rec.Time, Status: rec.Status, Duration: rec.Duration,
			})
			totalCount++
			if rec.Status == deploy.StateSuccess {
				successCount++
			}
			if len(rec.Time) >= 8 && rec.Time[:8] == today {
				todayCount++
			}
		}
	}

	sort.Slice(recent, func(i, j int) bool { return recent[i].Time > recent[j].Time })
	if len(recent) > 20 {
		recent = recent[:20]
	}

	successRate := 0.0
	if totalCount > 0 {
		successRate = float64(successCount) / float64(totalCount) * 100
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"servers":       len(servers),
		"repos":         len(repos),
		"projects":      len(projects),
		"today_deploys": todayCount,
		"success_rate":  successRate,
		"recent":        recent,
	})
}
