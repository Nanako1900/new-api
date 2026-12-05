package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// GetSelfBonuses returns the signed-in user's trust tier, real-paid unlock
// progress, and the lifecycle status of each one-time bonus bucket.
func GetSelfBonuses(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		common.ApiErrorStatus(c, http.StatusUnauthorized, common.NewMessage("Unauthorized, invalid user info"))
		return
	}
	overview, err := model.GetUserBonusOverview(userID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}
