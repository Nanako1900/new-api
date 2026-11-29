package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

// GetCommunityQRCode serves the configured public QR image on demand, without
// embedding its bytes in the status response fetched by every visitor.
func GetCommunityQRCode(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	value := common.OptionMap[system_setting.CommunityQRCodeOptionKey]
	common.OptionMapRWMutex.RUnlock()

	c.Header("Cache-Control", "no-store")
	data, mediaType := system_setting.DecodeCommunityQRCode(value)
	if data == nil {
		c.Status(http.StatusNotFound)
		return
	}

	filename := "community-qr.png"
	if mediaType == "image/jpeg" {
		filename = "community-qr.jpg"
	}
	c.Header("Content-Disposition", "inline; filename="+filename)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, mediaType, data)
}
