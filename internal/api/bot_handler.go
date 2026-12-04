package api

import (
	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/bot"
)

type BotHandler struct{}

func (h *BotHandler) List(c *gin.Context) {
	OK(c, bot.List())
}
