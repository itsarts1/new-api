package model

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
)

const (
	globalDailyTokenLimitEnv = "GLOBAL_DAILY_TOKEN_LIMIT"
	globalDailyTokenKeyPrefix = "new-api:global-daily-token-usage:"
	globalDailyTokenTTLSeconds = 172800
)

const incrementGlobalDailyTokenUsageScript = `
if redis.call("SET", KEYS[2], "1", "NX", "EX", ARGV[2]) then
	local total = redis.call("INCRBY", KEYS[1], ARGV[1])
	redis.call("EXPIRE", KEYS[1], ARGV[2])
	return total
end
return tonumber(redis.call("GET", KEYS[1]) or "0")
`

func parseGlobalDailyTokenLimit(raw string) (int64, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" {
		return 0, false, nil
	}

	limit, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || limit < 0 {
		return 0, true, fmt.Errorf("%s must be a non-negative integer", globalDailyTokenLimitEnv)
	}
	if limit == 0 {
		return 0, false, nil
	}
	return limit, true, nil
}

func globalDailyTokenUsageKey(now time.Time) string {
	return globalDailyTokenKeyPrefix + now.UTC().Format("2006-01-02")
}

// GlobalDailyTokenLimitStatus returns today's platform-wide token usage and
// configured limit. Redis is required whenever the limit is enabled so that
// every API request and application node observes the same counter.
func GlobalDailyTokenLimitStatus() (used, limit int64, enabled bool, err error) {
	limit, enabled, err = parseGlobalDailyTokenLimit(os.Getenv(globalDailyTokenLimitEnv))
	if err != nil || !enabled {
		return 0, limit, enabled, err
	}
	if !common.RedisEnabled || common.RDB == nil {
		return 0, limit, true, errors.New("Redis is required when GLOBAL_DAILY_TOKEN_LIMIT is enabled")
	}

	used, err = common.RDB.Get(context.Background(), globalDailyTokenUsageKey(time.Now())).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, limit, true, nil
	}
	if err != nil {
		return 0, limit, true, fmt.Errorf("read global daily token usage: %w", err)
	}
	return used, limit, true, nil
}

// AddGlobalDailyTokenUsage records actual prompt plus completion tokens once
// per request. The date-scoped Redis key rolls over automatically at 00:00 UTC.
func AddGlobalDailyTokenUsage(requestID string, tokens int64) error {
	if tokens < 0 {
		return errors.New("global daily token usage cannot be negative")
	}
	if tokens == 0 {
		return nil
	}

	_, _, enabled, err := parseGlobalDailyTokenLimit(os.Getenv(globalDailyTokenLimitEnv))
	if err != nil || !enabled {
		return err
	}
	if !common.RedisEnabled || common.RDB == nil {
		return errors.New("Redis is required when GLOBAL_DAILY_TOKEN_LIMIT is enabled")
	}
	if requestID == "" {
		requestID = common.NewRequestId()
	}

	now := time.Now().UTC()
	date := now.Format("2006-01-02")
	counterKey := globalDailyTokenUsageKey(now)
	dedupeKey := "new-api:global-daily-token-recorded:" + date + ":" + requestID
	_, err = common.RDB.Eval(
		context.Background(),
		incrementGlobalDailyTokenUsageScript,
		[]string{counterKey, dedupeKey},
		tokens,
		globalDailyTokenTTLSeconds,
	).Result()
	if err != nil {
		return fmt.Errorf("record global daily token usage: %w", err)
	}
	return nil
}
