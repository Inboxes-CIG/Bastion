package api

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/worker"
	"gorm.io/gorm"
)

type WorkerHandler struct {
	DB      *gorm.DB
	Current string
}

type workerView struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Hostname      string    `json:"hostname"`
	IP            string    `json:"ip"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	Online        bool      `json:"online"`
	Current       bool      `json:"current"`
}

func (h *WorkerHandler) List(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var workers []db.Worker
	if err := h.DB.Order("name").Find(&workers).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	now := time.Now()
	out := make([]workerView, 0, len(workers))
	for _, w := range workers {
		out = append(out, workerView{
			ID:            w.ID.String(),
			Name:          w.Name,
			Hostname:      w.Hostname,
			IP:            w.IP,
			LastHeartbeat: w.LastHeartbeat,
			Online:        !w.LastHeartbeat.IsZero() && now.Sub(w.LastHeartbeat) < worker.DeadAfter,
			Current:       w.Name == h.Current,
		})
	}
	OK(c, gin.H{"workers": out, "current": h.Current, "dead_after_seconds": int(worker.DeadAfter.Seconds())})
}
