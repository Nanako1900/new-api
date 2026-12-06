package middleware

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

const zeroPaidRestrictedContextKey = "zero_paid_restricted"

type zeroPaidRPMBucket struct {
	mu         sync.Mutex
	timestamps []time.Time
}

var (
	zeroPaidRPMBuckets     sync.Map // map[int]*zeroPaidRPMBucket
	zeroPaidInFlightCounts sync.Map // map[int]*atomic.Int64
)

// ResetZeroPaidGuardForTest clears in-memory RPM and concurrency counters.
func ResetZeroPaidGuardForTest() {
	zeroPaidRPMBuckets.Range(func(k, _ any) bool {
		zeroPaidRPMBuckets.Delete(k)
		return true
	})
	zeroPaidInFlightCounts.Range(func(k, _ any) bool {
		zeroPaidInFlightCounts.Delete(k)
		return true
	})
}

func allowZeroPaidRPM(ctx context.Context, userID, maxRPM int) bool {
	if maxRPM <= 0 {
		return true
	}
	if common.RedisEnabled && common.RDB != nil {
		bucket := time.Now().Unix() / 60
		key := fmt.Sprintf("zeroPaidRPM:%d:%d", userID, bucket)
		count, err := common.RDB.Incr(ctx, key).Result()
		if err == nil {
			if count == 1 {
				_ = common.RDB.Expire(ctx, key, 90*time.Second).Err()
			}
			return count <= int64(maxRPM)
		}
	}

	raw, _ := zeroPaidRPMBuckets.LoadOrStore(userID, &zeroPaidRPMBucket{})
	bucket := raw.(*zeroPaidRPMBucket)
	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-time.Minute)
	kept := bucket.timestamps[:0]
	for _, ts := range bucket.timestamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxRPM {
		bucket.timestamps = kept
		return false
	}
	bucket.timestamps = append(kept, now)
	return true
}

func acquireZeroPaidConcurrency(userID, maxConcurrency int) (release func(), ok bool) {
	if maxConcurrency <= 0 {
		return func() {}, true
	}
	raw, _ := zeroPaidInFlightCounts.LoadOrStore(userID, &atomic.Int64{})
	counter := raw.(*atomic.Int64)
	for {
		cur := counter.Load()
		if cur >= int64(maxConcurrency) {
			return nil, false
		}
		if counter.CompareAndSwap(cur, cur+1) {
			return func() {
				counter.Add(-1)
			}, true
		}
	}
}

// ZeroPaidRelayGuard applies gentle RPM, concurrency, and high-cost model
// guards to unpaid trial accounts on /v1/* routes to deter multi-account API
// key pooling without affecting paying or high-trust (T3) users.
func ZeroPaidRelayGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := operation_setting.GetBonusRiskSetting()
		if !cfg.Enabled || !cfg.ZeroPaidGuardEnabled {
			c.Next()
			return
		}
		userID := c.GetInt("id")
		if userID <= 0 {
			c.Next()
			return
		}

		status, err := model.GetUserRelayRiskStatus(userID)
		if err != nil {
			// Fail open on transient lookup error so paying users are never disrupted.
			c.Next()
			return
		}
		if status.Role >= common.RoleAdminUser || status.HasRealPaid {
			c.Next()
			return
		}
		if !cfg.ZeroPaidGuardApplyToT3 && status.TrustTier >= model.TrustTierT3 {
			c.Next()
			return
		}

		c.Set(zeroPaidRestrictedContextKey, true)

		if !allowZeroPaidRPM(c.Request.Context(), userID, cfg.ZeroPaidMaxRPM) {
			abortWithOpenAiMessage(c, http.StatusTooManyRequests, "Free trial rate limit exceeded. Bind a LinuxDO account or top up to unlock standard limits.")
			return
		}
		release, ok := acquireZeroPaidConcurrency(userID, cfg.ZeroPaidMaxConcurrency)
		if !ok {
			abortWithOpenAiMessage(c, http.StatusTooManyRequests, "Free trial concurrency limit exceeded. Bind a LinuxDO account or top up to unlock standard limits.")
			return
		}
		defer release()

		c.Next()
	}
}
