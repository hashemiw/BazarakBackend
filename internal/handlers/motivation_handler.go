package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/hashemiw/BazarakBackend/internal/learning"
	"time"
)

func (h *LearningHandler) Motivation(c *gin.Context) {
	m, err := learning.GetMotivation(h.DB, c.MustGet("user_id").(uint), time.Now())
	if err != nil {
		learningError(c, err)
		return
	}
	c.JSON(200, m)
}
