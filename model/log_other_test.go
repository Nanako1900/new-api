package model

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogOtherScopesAndMerges(t *testing.T) {
	var other LogOther

	assert.True(t, other.SetPublic("request_path", "/v1/chat/completions"))
	other.MergePublic(map[string]any{
		"zero": 0,
	})
	assert.True(t, other.SetAdmin("use_channel", []string{"channel-a"}))
	other.MergeAdmin(map[string]any{
		"rejected": false,
	})
	assert.True(t, other.SetRoot("upstream_request_id", "upstream-private"))
	other.MergeRoot(map[string]any{
		"generation": 0,
	})
	assert.True(t, other.SetAudit("method", "POST"))
	other.MergeAudit(map[string]any{
		"success": false,
	})

	require.JSONEq(t, `{
		"request_path": "/v1/chat/completions",
		"zero": 0,
		"admin_info": {
			"use_channel": ["channel-a"],
			"rejected": false
		},
		"root_info": {
			"upstream_request_id": "upstream-private",
			"generation": 0
		},
		"audit_info": {
			"method": "POST",
			"success": false
		}
	}`, other.JSONString())
}

func TestLogOtherRejectsSensitivePublicFields(t *testing.T) {
	other := NewLogOther()

	for _, key := range []string{
		"admin_info",
		"root_info",
		"audit_info",
		"channel_id",
		"channel_name",
		"channel_type",
		"reject_reason",
	} {
		assert.False(t, other.SetPublic(key, "must-not-leak"), key)
	}
	other.MergePublic(map[string]any{
		"request_path": "/v1/responses",
		"channel_name": "still-must-not-leak",
		"admin_info":   map[string]any{"secret": true},
	})

	require.JSONEq(t, `{"request_path":"/v1/responses"}`, other.JSONString())
	require.JSONEq(t, `{}`, NewLogOther().JSONString())
}

func TestLogOtherJSONStringDoesNotMutateReceiver(t *testing.T) {
	other := NewLogOther()
	require.True(t, other.SetPublic("request_path", "/v1/chat/completions"))
	require.True(t, other.SetAdmin("rejected", false))

	before := other.Snapshot()
	first := other.JSONString()
	after := other.Snapshot()
	second := other.JSONString()

	require.Equal(t, before, after)
	require.Equal(t, first, second)
}

func TestRecordLogIPDefaultEnabledAndOptOut(t *testing.T) {
	prevLogConsume := common.LogConsumeEnabled
	prevDataExport := common.DataExportEnabled
	common.LogConsumeEnabled = true
	common.DataExportEnabled = false
	t.Cleanup(func() {
		common.LogConsumeEnabled = prevLogConsume
		common.DataExportEnabled = prevDataExport
	})

	gin.SetMode(gin.TestMode)
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := openGlobalLogTestDB(t, dialect)
			require.NoError(t, db.AutoMigrate(&User{}))

			prevDB, prevMainType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = prevDB
				common.SetMainDatabaseType(prevMainType)
				initCol()
			})

			for _, tc := range []struct {
				name    string
				userID  int
				setting string
				wantIP  string
			}{
				{name: "unset setting defaults to recording client IP", userID: 201, setting: "", wantIP: "203.0.113.55"},
				{name: "empty json object defaults to recording client IP", userID: 202, setting: `{}`, wantIP: "203.0.113.55"},
				{name: "explicit true records client IP", userID: 203, setting: `{"record_ip_log":true}`, wantIP: "203.0.113.55"},
				{name: "explicit false omits client IP", userID: 204, setting: `{"record_ip_log":false}`, wantIP: ""},
			} {
				t.Run(tc.name, func(t *testing.T) {
					user := &User{
						Id:       tc.userID,
						Username: fmt.Sprintf("log-ip-%d", tc.userID),
						Password: "password123",
						Role:     common.RoleCommonUser,
						Status:   common.UserStatusEnabled,
						Group:    "default",
						AffCode:  fmt.Sprintf("aff-log-%d", tc.userID),
						Setting:  tc.setting,
					}
					require.NoError(t, DB.Create(user).Error)

					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
					req.RemoteAddr = "203.0.113.55:44321"
					c.Request = req
					c.Set("username", user.Username)
					c.Set(common.RequestIdKey, fmt.Sprintf("req-consume-%d", tc.userID))

					RecordConsumeLog(c, user.Id, RecordConsumeLogParams{
						ModelName: "gpt-4o",
						TokenName: "default",
						Group:     "default",
					})

					c.Set(common.RequestIdKey, fmt.Sprintf("req-error-%d", tc.userID))
					RecordErrorLog(c, user.Id, 1, "gpt-4o", "default", "upstream error", 1, 1, false, "default", nil)

					var logs []Log
					require.NoError(t, LOG_DB.Where("user_id = ?", user.Id).Order("id asc").Find(&logs).Error)
					require.Len(t, logs, 2)
					assert.Equal(t, LogTypeConsume, logs[0].Type)
					assert.Equal(t, tc.wantIP, logs[0].Ip)
					assert.Equal(t, LogTypeError, logs[1].Type)
					assert.Equal(t, tc.wantIP, logs[1].Ip)
				})
			}
		})
	}
}
