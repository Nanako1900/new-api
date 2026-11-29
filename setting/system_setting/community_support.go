package system_setting

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const CommunityQRCodeOptionKey = "CommunitySupportQRCode"

const (
	communityQRMaxBytes     = 512 * 1024
	communityQRMaxDimension = 2048
)

// DecodeCommunityQRCode only serves bounded raster data with a matching media type.
func DecodeCommunityQRCode(value string) ([]byte, string) {
	header, encoded, ok := strings.Cut(value, ",")
	if !ok || len(encoded) > base64.StdEncoding.EncodedLen(communityQRMaxBytes) {
		return nil, ""
	}
	var mediaType string
	switch header {
	case "data:image/png;base64":
		mediaType = "image/png"
	case "data:image/jpeg;base64":
		mediaType = "image/jpeg"
	default:
		return nil, ""
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > communityQRMaxBytes || http.DetectContentType(data) != mediaType {
		return nil, ""
	}
	return data, mediaType
}

func ValidateCommunityQRCode(value string) error {
	if value == "" {
		return nil
	}
	invalidImage := common.NewMessage("Choose a valid PNG or JPG image up to 512 KB and 2048 × 2048 pixels.")
	data, _ := DecodeCommunityQRCode(value)
	if data == nil {
		return invalidImage
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || max(config.Width, config.Height) > communityQRMaxDimension {
		return invalidImage
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return invalidImage
	}
	return nil
}
