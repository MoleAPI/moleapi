package relay

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupRelaySecurityTestDB(t *testing.T) {
	t.Helper()
	prevDB := model.DB
	prevRedis := common.RedisEnabled
	prevMemCache := common.MemoryCacheEnabled
	prevCountToken := constant.CountToken
	t.Cleanup(func() {
		model.DB = prevDB
		common.RedisEnabled = prevRedis
		common.MemoryCacheEnabled = prevMemCache
		constant.CountToken = prevCountToken
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.UserSubscription{}))

	model.DB = db
	common.RedisEnabled = false
	common.MemoryCacheEnabled = false
	require.NoError(t, i18n.Init())
	constant.CountToken = true
}

func TestPrepareRequestBillingRejectsExhaustedBalanceBeforeExternalURLFetch(t *testing.T) {
	setupRelaySecurityTestDB(t)

	var hits atomic.Int32
	extSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
	}))
	defer extSrv.Close()

	user := model.User{
		Username: "debt-user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
		Quota:    -225000,
	}
	require.NoError(t, model.DB.Create(&user).Error)

	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{"type": "text", "text": "describe"},
					map[string]any{"type": "image_url", "image_url": map[string]any{"url": extSrv.URL + "/probe.png"}},
				},
			},
		},
	}
	info := &relaycommon.RelayInfo{
		UserId:          user.Id,
		UserGroup:       "default",
		UsingGroup:      "default",
		TokenUnlimited:  true,
		OriginModelName: "gpt-4o",
		RelayFormat:     types.RelayFormatOpenAI,
		Request:         req,
	}

	apiErr := PrepareRequestBilling(c, info)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.PublicStatusCode())
	assert.Equal(t, types.ErrorCodeInsufficientUserQuota, apiErr.GetErrorCode())
	assert.Equal(t, int32(0), hits.Load(), "exhausted balance must reject before outbound URL fetch")
}

func TestApplyLowBalancePreConsumeFloor(t *testing.T) {
	setupRelaySecurityTestDB(t)
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name           string
		userQuota      int
		tokenUnlimited bool
		tokenQuota     int
		initialReserve int
		want           int
	}{
		{name: "free trial 0.05 gets 0.01 floor", userQuota: 25000, tokenUnlimited: true, initialReserve: 100, want: 5000},
		{name: "tiny balance clamps to remaining quota", userQuota: 1200, tokenUnlimited: true, initialReserve: 50, want: 1200},
		{name: "limited token clamps to token quota", userQuota: 25000, tokenUnlimited: false, tokenQuota: 2000, initialReserve: 50, want: 2000},
		{name: "funded account above 0.50 unchanged", userQuota: 500000, tokenUnlimited: true, initialReserve: 100, want: 100},
		{name: "already above floor unchanged", userQuota: 25000, tokenUnlimited: true, initialReserve: 8000, want: 8000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := model.User{Username: tc.name, AffCode: tc.name, Status: common.UserStatusEnabled, Group: "default", Quota: tc.userQuota}
			require.NoError(t, model.DB.Create(&u).Error)

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			if !tc.tokenUnlimited {
				c.Set("token_quota", tc.tokenQuota)
			}
			info := &relaycommon.RelayInfo{UserId: u.Id, TokenUnlimited: tc.tokenUnlimited}
			got := service.ApplyLowBalancePreConsumeFloor(c, info, tc.initialReserve)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSanitizeMidjourneyImageContentType(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{raw: "", want: "image/jpeg", ok: true},
		{raw: "image/png", want: "image/png", ok: true},
		{raw: "IMAGE/WEBP; charset=binary", want: "image/webp", ok: true},
		{raw: "text/html; charset=utf-8", want: "", ok: false},
		{raw: "image/svg+xml", want: "", ok: false},
		{raw: "application/javascript", want: "", ok: false},
		{raw: "not/a/valid/mime", want: "", ok: false},
	}
	for _, tc := range cases {
		got, ok := sanitizeMidjourneyImageContentType(tc.raw)
		assert.Equal(t, tc.ok, ok, tc.raw)
		assert.Equal(t, tc.want, got, tc.raw)
	}
}
