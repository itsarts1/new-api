package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseGlobalDailyTokenLimit(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		limit   int64
		enabled bool
		wantErr bool
	}{
		{name: "unset", raw: "", enabled: false},
		{name: "disabled", raw: "0", enabled: false},
		{name: "configured", raw: "2500000", limit: 2500000, enabled: true},
		{name: "whitespace", raw: " 2500000 ", limit: 2500000, enabled: true},
		{name: "negative", raw: "-1", enabled: true, wantErr: true},
		{name: "invalid", raw: "many", enabled: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limit, enabled, err := parseGlobalDailyTokenLimit(tt.raw)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.limit, limit)
			require.Equal(t, tt.enabled, enabled)
		})
	}
}

func TestGlobalDailyTokenUsageKeyUsesUTCDate(t *testing.T) {
	input := time.Date(2026, time.December, 7, 1, 30, 0, 0, time.FixedZone("UTC-6", -6*60*60))
	require.Equal(t, "new-api:global-daily-token-usage:2026-12-07", globalDailyTokenUsageKey(input))
}
