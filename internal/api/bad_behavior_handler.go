package api

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/autoban"
	"github.com/inboxes-cig/bastion/internal/settings"
)

type BadBehaviorHandler struct {
	Settings *settings.Store
	AutoBan  *autoban.Detector
}

func (h *BadBehaviorHandler) Get(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	OK(c, h.Settings.Get().Security.BadBehavior)
}

type badBehaviorRequest struct {
	Enabled       bool   `json:"enabled"`
	Statuses      []int  `json:"statuses"`
	Threshold     int    `json:"threshold"`
	WindowSeconds int    `json:"window_seconds"`
	FirstBan      string `json:"first_ban"`
	SecondBan     string `json:"second_ban"`
}

func (h *BadBehaviorHandler) Update(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req badBehaviorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if len(req.Statuses) == 0 {
		BadRequest(c, "at least one status code is required")
		return
	}
	seen := map[int]bool{}
	for _, s := range req.Statuses {
		if s < 400 || s > 499 || s == 429 || s == 444 {
			BadRequest(c, fmt.Sprintf("status %d cannot be counted", s))
			return
		}
		if seen[s] {
			BadRequest(c, fmt.Sprintf("duplicate status %d", s))
			return
		}
		seen[s] = true
	}
	if req.Threshold < 1 || req.Threshold > 10000 {
		BadRequest(c, "threshold must be between 1 and 10000")
		return
	}
	if req.WindowSeconds < 1 || req.WindowSeconds > 86400 {
		BadRequest(c, "window_seconds must be between 1 and 86400")
		return
	}
	for name, value := range map[string]string{"first_ban": req.FirstBan, "second_ban": req.SecondBan} {
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 || d > 8760*time.Hour {
			BadRequest(c, name+" must be a duration like 10m or 24h")
			return
		}
	}

	bb := settings.BadBehavior{
		Enabled:       req.Enabled,
		Statuses:      req.Statuses,
		Threshold:     req.Threshold,
		WindowSeconds: req.WindowSeconds,
		FirstBan:      req.FirstBan,
		SecondBan:     req.SecondBan,
	}
	if err := h.Settings.UpdateBadBehavior(bb); err != nil {
		InternalError(c, err.Error())
		return
	}
	if h.AutoBan != nil {
		h.AutoBan.UpdateConfig(autoban.Config{
			Enabled:       bb.Enabled,
			Statuses:      bb.Statuses,
			Threshold:     bb.Threshold,
			WindowSeconds: bb.WindowSeconds,
		})
	}
	audit.SetDetail(c, "Bad-Behavior-Einstellungen geändert")
	OK(c, h.Settings.Get().Security.BadBehavior)
}
