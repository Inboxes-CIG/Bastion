package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/extblocklist"
	"gorm.io/gorm"
)

type ExternalBlocklistHandler struct {
	DB      *gorm.DB
	Manager *extblocklist.Manager
}

func (h *ExternalBlocklistHandler) List(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var rows []db.ExternalBlocklist
	if err := h.DB.Order("name").Find(&rows).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, rows)
}

type externalBlocklistRequest struct {
	Enabled         *bool `json:"enabled"`
	IntervalSeconds *int  `json:"interval_seconds"`
}

func (h *ExternalBlocklistHandler) Update(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var req externalBlocklistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	var row db.ExternalBlocklist
	if err := h.DB.First(&row, "id = ?", id).Error; err != nil {
		NotFound(c, "blocklist not found")
		return
	}
	if req.IntervalSeconds != nil {
		if *req.IntervalSeconds < 300 {
			BadRequest(c, "interval_seconds must be at least 300")
			return
		}
		if err := h.DB.Model(&row).Update("interval_seconds", *req.IntervalSeconds).Error; err != nil {
			InternalError(c, err.Error())
			return
		}
	}
	if req.Enabled != nil {
		if err := h.Manager.SetEnabled(row.Slug, *req.Enabled); err != nil {
			InternalError(c, err.Error())
			return
		}
	}
	if err := h.DB.First(&row, "id = ?", id).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, row)
}

func (h *ExternalBlocklistHandler) Refresh(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var row db.ExternalBlocklist
	if err := h.DB.First(&row, "id = ?", id).Error; err != nil {
		NotFound(c, "blocklist not found")
		return
	}
	h.Manager.RefreshAsync(row.Slug)
	c.JSON(http.StatusAccepted, gin.H{"status": "refresh started", "slug": row.Slug})
}
