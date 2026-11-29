package controller

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommunitySupportQRCode(t *testing.T) {
	var pngImage, jpgImage bytes.Buffer
	// An uncompressed image puts the option above 64 KiB, as a real upload can.
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, encoder.Encode(&pngImage, image.NewGray(image.Rect(0, 0, 256, 256))))
	require.NoError(t, jpeg.Encode(&jpgImage, image.NewGray(image.Rect(0, 0, 96, 96)), nil))

	for _, dialect := range []struct{ name, env string }{
		{name: "sqlite"},
		{name: "mysql", env: "TEST_MYSQL_DSN"},
		{name: "postgres", env: "TEST_POSTGRES_DSN"},
	} {
		t.Run(dialect.name, func(t *testing.T) {
			dsn := os.Getenv(dialect.env)
			if dialect.env != "" && dsn == "" {
				t.Skipf("%s is not configured", dialect.env)
			}
			db, _ := newAuditTestDatabase(t, dialect.name, dsn)
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.SystemTask{}, &model.CacheSubsidyCampaign{}, &model.User{}, &model.AuditLog{}))
			operator := model.User{Username: "community-admin", Role: common.RoleRootUser, AffCode: "comm"}
			require.NoError(t, db.Create(&operator).Error)
			originalDB, originalLogDB := model.DB, model.LOG_DB
			originalMainType, originalLogType := common.MainDatabaseType(), common.LogDatabaseType()
			originalRedisEnabled := common.RedisEnabled
			model.DB, model.LOG_DB = db, db
			databaseType := common.DatabaseType(dialect.name)
			common.SetDatabaseTypes(databaseType, databaseType)
			common.RedisEnabled = false
			common.OptionMapRWMutex.Lock()
			originalOptions := common.OptionMap
			common.OptionMap = make(map[string]string)
			common.OptionMapRWMutex.Unlock()
			t.Cleanup(func() {
				model.DB, model.LOG_DB = originalDB, originalLogDB
				common.SetDatabaseTypes(originalMainType, originalLogType)
				common.RedisEnabled = originalRedisEnabled
				common.OptionMapRWMutex.Lock()
				common.OptionMap = originalOptions
				common.OptionMapRWMutex.Unlock()
			})

			var version string
			versionQuery := "SELECT version()"
			if dialect.name == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)

			router := gin.New()
			router.GET("/api/status", GetStatus)
			router.PUT("/api/option/", func(c *gin.Context) {
				c.Set("id", operator.Id)
				c.Set("username", operator.Username)
				c.Set("role", operator.Role)
				UpdateOption(c)
			})
			router.GET("/api/community/qr-code", GetCommunityQRCode)
			optionKey := system_setting.CommunityQRCodeOptionKey
			for _, step := range []struct {
				name      string
				mediaType string
				filename  string
				image     []byte
			}{
				{name: "unconfigured"},
				{name: "upload", mediaType: "image/png", filename: "community-qr.png", image: pngImage.Bytes()},
				{name: "replace", mediaType: "image/jpeg", filename: "community-qr.jpg", image: jpgImage.Bytes()},
				{name: "remove"},
			} {
				t.Run(step.name, func(t *testing.T) {
					enabled := step.image != nil
					value := ""
					if enabled {
						value = "data:" + step.mediaType + ";base64," + base64.StdEncoding.EncodeToString(step.image)
					}
					if step.name != "unconfigured" {
						body, err := common.Marshal(map[string]string{"key": optionKey, "value": value})
						require.NoError(t, err)
						response := httptest.NewRecorder()
						router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/api/option/", bytes.NewReader(body)))
						require.Equal(t, http.StatusOK, response.Code)
						var result struct {
							Success bool `json:"success"`
						}
						require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
						require.True(t, result.Success, response.Body.String())
						var saved model.Option
						require.NoError(t, db.First(&saved, &model.Option{Key: optionKey}).Error)
						assert.Equal(t, value, saved.Value)
						common.OptionMapRWMutex.Lock()
						delete(common.OptionMap, optionKey)
						common.OptionMapRWMutex.Unlock()
						require.NoError(t, model.LoadOptionsFromDatabase())
					}

					status := httptest.NewRecorder()
					router.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/status", nil))
					require.Equal(t, http.StatusOK, status.Code)
					var payload struct {
						Data struct {
							CommunitySupportEnabled *bool `json:"community_support_enabled"`
						} `json:"data"`
					}
					require.NoError(t, common.Unmarshal(status.Body.Bytes(), &payload))
					require.NotNil(t, payload.Data.CommunitySupportEnabled)
					assert.Equal(t, enabled, *payload.Data.CommunitySupportEnabled)
					assert.NotContains(t, status.Body.String(), "data:image/")

					qr := httptest.NewRecorder()
					router.ServeHTTP(qr, httptest.NewRequest(http.MethodGet, "/api/community/qr-code", nil))
					assert.Equal(t, "no-store", qr.Header().Get("Cache-Control"))
					if !enabled {
						assert.Equal(t, http.StatusNotFound, qr.Code)
						return
					}
					require.Equal(t, http.StatusOK, qr.Code)
					assert.Equal(t, step.mediaType, qr.Header().Get("Content-Type"))
					assert.Equal(t, "inline; filename="+step.filename, qr.Header().Get("Content-Disposition"))
					assert.Equal(t, "nosniff", qr.Header().Get("X-Content-Type-Options"))
					assert.Equal(t, step.image, qr.Body.Bytes())
				})
			}
		})
	}
}

func TestCommunitySupportQRCodeRejectsInvalidUploads(t *testing.T) {
	var valid, wide bytes.Buffer
	require.NoError(t, png.Encode(&valid, image.NewGray(image.Rect(0, 0, 16, 16))))
	require.NoError(t, png.Encode(&wide, image.NewGray(image.Rect(0, 0, 2049, 16))))
	const pngPrefix = "data:image/png;base64,"
	for _, tc := range []struct{ name, value string }{
		{name: "external URL", value: "https://example.com/group.png"},
		{name: "unsupported format", value: "data:image/gif;base64,R0lGODlh"},
		{name: "wrong declared format", value: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(valid.Bytes())},
		{name: "truncated image", value: pngPrefix + base64.StdEncoding.EncodeToString(valid.Bytes()[:40])},
		{name: "oversized dimensions", value: pngPrefix + base64.StdEncoding.EncodeToString(wide.Bytes())},
		{name: "oversized payload", value: pngPrefix + strings.Repeat("A", base64.StdEncoding.EncodedLen(512*1024)+4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// An invalid option must fail before reaching storage: no DB fixture is needed.
			require.Error(t, model.UpdateOption(system_setting.CommunityQRCodeOptionKey, tc.value))
		})
	}
}

func TestCommunitySupportQRCodeRejectsNonCanonicalOptionKeys(t *testing.T) {
	key := system_setting.CommunityQRCodeOptionKey
	for _, alias := range []string{strings.ToLower(key), key + " "} {
		require.Error(t, model.UpdateOption(alias, ""))
	}
}
