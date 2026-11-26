package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type LargeCustomerBalanceHandler struct {
	svc *service.LargeCustomerBalanceService
}

func NewLargeCustomerBalanceHandler(svc *service.LargeCustomerBalanceService) *LargeCustomerBalanceHandler {
	return &LargeCustomerBalanceHandler{svc}
}
func (h *LargeCustomerBalanceHandler) List(c *gin.Context) {
	v, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
func (h *LargeCustomerBalanceHandler) Save(c *gin.Context) {
	var r service.LargeCustomerBalanceRule
	if err := c.ShouldBindJSON(&r); err != nil {
		response.BadRequest(c, "规则格式无效")
		return
	}
	if err := service.ValidateLargeCustomerBalanceRule(r); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	id, err := h.svc.Save(c.Request.Context(), r)
	if err != nil {
		response.BadRequest(c, "保存失败：用户不存在、已被选择或规则已变更")
		return
	}
	response.Success(c, gin.H{"id": id})
}
func (h *LargeCustomerBalanceHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "规则编号无效")
		return
	}
	if err = h.svc.Delete(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}
func (h *LargeCustomerBalanceHandler) Test(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "规则编号无效")
		return
	}
	if err = h.svc.Test(c.Request.Context(), id); err != nil {
		response.BadRequest(c, "规则不存在、已停用或测试过于频繁")
		return
	}
	response.Success(c, gin.H{"queued": true})
}
func (h *LargeCustomerBalanceHandler) Events(c *gin.Context) {
	v, err := h.svc.Events(c.Request.Context(), 0, false)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}
func (h *LargeCustomerBalanceHandler) Pair(c *gin.Context) {
	token, err := h.svc.RotateClientToken(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"token": token, "path": "/api/v1/balance-alerts/events"})
}

// ClientEvents uses a dedicated revocable read-only token, never the administrator's password/JWT.
func (h *LargeCustomerBalanceHandler) ClientEvents(c *gin.Context) {
	token, bearer := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !bearer || !h.svc.Authenticate(c.Request.Context(), token) {
		response.Unauthorized(c, "Invalid reminder client token")
		return
	}
	raw := c.GetHeader("Last-Event-ID")
	if raw == "" {
		raw = c.Query("after")
	}
	var after int64
	if raw != "" {
		var err error
		after, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || after < 0 {
			response.BadRequest(c, "Invalid event cursor")
			return
		}
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-store")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	_, _ = fmt.Fprint(c.Writer, "retry: 3000\n: connected\n\n")
	c.Writer.Flush()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	for {
		if !h.svc.Authenticate(c.Request.Context(), token) {
			return
		}
		events, err := h.svc.Events(c.Request.Context(), after, true)
		if err != nil {
			return
		}
		for _, e := range events {
			data, _ := json.Marshal(e)
			if _, err = fmt.Fprintf(c.Writer, "id: %d\nevent: balance_low\ndata: %s\n\n", e.ID, data); err != nil {
				return
			}
			after = e.ID
		}
		if _, err = fmt.Fprint(c.Writer, ": heartbeat\n\n"); err != nil {
			return
		}
		c.Writer.Flush()
		select {
		case <-c.Request.Context().Done():
			return
		case <-deadline.C:
			return
		case <-ticker.C:
		}
	}
}
