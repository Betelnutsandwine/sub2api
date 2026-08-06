package userconsole

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"

	"github.com/gin-gonic/gin"
)

// UserConsoleHandler handles user-facing console aggregate endpoints.
type UserConsoleHandler struct {
	userConsoleService *UserConsoleService
}

// NewUserConsoleHandler creates a new user console handler.
func NewUserConsoleHandler(userConsoleService *UserConsoleService) *UserConsoleHandler {
	return &UserConsoleHandler{userConsoleService: userConsoleService}
}

// Overview returns backend-collected data for the user console homepage.
// GET /api/v1/user-console/overview
func (h *UserConsoleHandler) Overview(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	out, err := h.userConsoleService.Overview(c.Request.Context(), subject.UserID, c.Query("range"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, out)
}

// PersonalRedemptions returns recent personal redemption activity.
// GET /api/v1/user-console/redemptions
func (h *UserConsoleHandler) PersonalRedemptions(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultPersonalRedemptionLimit)))
	if err != nil {
		limit = defaultPersonalRedemptionLimit
	}
	out, err := h.userConsoleService.PersonalRedemptions(c.Request.Context(), subject.UserID, limit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, out)
}
