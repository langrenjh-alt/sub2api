package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAIRecordUsage_FreeOpenAIUltrafast(t *testing.T) {
	const (
		groupID   = 77
		model     = "gpt-6-astra"
		groupRate = 0.5
	)
	tokens := UsageTokens{InputTokens: 700, OutputTokens: 500, CacheReadTokens: 200, CacheCreationTokens: 100}
	for _, tc := range []struct {
		name, platform, accountType, sentTier, observedTier, wantTier string
		enabled                                                       bool
	}{
		{"enabled API key", PlatformOpenAI, AccountTypeAPIKey, "ultrafast", "ultrafast", "standard", true},
		{"enabled composite OAuth", PlatformComposite, AccountTypeOAuth, "ultrafast", "default", "standard", true},
		{"disabled", PlatformOpenAI, AccountTypeOAuth, "ultrafast", "default", "ultrafast", false},
		{"priority unchanged", PlatformOpenAI, AccountTypeOAuth, "priority", "default", "priority", true},
		{"flex unchanged", PlatformOpenAI, AccountTypeAPIKey, "flex", "flex", "flex", true},
		{"authoritative downgrade preserved", PlatformOpenAI, AccountTypeAPIKey, "ultrafast", "flex", "flex", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			billingRepo := &openAIRecordUsageBillingRepoStub{}
			svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.usageBillingRepo = billingRepo
			cache := newEmptyChannelCache()
			cache.channelByGroupID[groupID] = &Channel{ID: 1, Status: StatusActive}
			cache.groupPlatform[groupID] = tc.platform
			cache.loadedAt = time.Now()
			svc.channelService = &ChannelService{}
			svc.channelService.cache.Store(cache)
			svc.resolver = NewModelPricingResolver(svc.channelService, svc.billingService)

			sentTier := tc.sentTier
			result := &OpenAIForwardResult{
				RequestID:                   "resp_free_ultrafast",
				Model:                       model,
				ServiceTier:                 &sentTier,
				UpstreamResponseServiceTier: tc.observedTier,
				Usage: OpenAIUsage{
					InputTokens:              tokens.InputTokens + tokens.CacheReadTokens + tokens.CacheCreationTokens,
					OutputTokens:             tokens.OutputTokens,
					CacheReadInputTokens:     tokens.CacheReadTokens,
					CacheCreationInputTokens: tokens.CacheCreationTokens,
				},
			}
			err := svc.RecordUsage(ctx, &OpenAIRecordUsageInput{
				Result: result,
				APIKey: &APIKey{ID: 1, GroupID: i64p(groupID), Group: &Group{
					ID: groupID, Platform: tc.platform, RateMultiplier: groupRate,
					FreeOpenAIUltrafast: tc.enabled,
				}},
				User:    &User{ID: 2},
				Account: &Account{ID: 3, Platform: PlatformOpenAI, Type: tc.accountType},
			})
			require.NoError(t, err)
			if tc.wantTier == "standard" {
				require.Equal(t, tc.sentTier, *result.ServiceTier, "accounting must not rewrite the forwarded tier")
			}
			require.NotNil(t, usageRepo.lastLog)
			log := usageRepo.lastLog
			require.NotNil(t, log.ServiceTier)
			require.Equal(t, tc.wantTier, *log.ServiceTier)

			expected, err := svc.billingService.CalculateCostWithServiceTier(model, tokens, groupRate, tc.wantTier)
			require.NoError(t, err)
			require.Positive(t, expected.TotalCost)
			require.InDelta(t, expected.InputCost, log.InputCost, 1e-12)
			require.InDelta(t, expected.OutputCost, log.OutputCost, 1e-12)
			require.InDelta(t, expected.CacheReadCost, log.CacheReadCost, 1e-12)
			require.InDelta(t, expected.CacheCreationCost, log.CacheCreationCost, 1e-12)
			require.InDelta(t, expected.TotalCost, log.TotalCost, 1e-12)
			require.InDelta(t, expected.ActualCost, log.ActualCost, 1e-12)
			require.NotNil(t, log.AccountStatsCost)
			require.InDelta(t, expected.TotalCost, *log.AccountStatsCost, 1e-12)
			require.NotNil(t, billingRepo.lastCmd)
			require.InDelta(t, expected.ActualCost, billingRepo.lastCmd.BalanceCost, 1e-12)
			t.Logf("sent=%s observed=%s recorded=%s total=%.8f balance=%.8f account_stats=%.8f",
				tc.sentTier, tc.observedTier, *log.ServiceTier, log.TotalCost, billingRepo.lastCmd.BalanceCost, *log.AccountStatsCost)
		})
	}
}
