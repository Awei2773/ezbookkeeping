package reconciliation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fundingTestAccounts() []FundingAccount {
	return []FundingAccount{
		{AccountId: 11, Name: "招行储蓄卡", Kind: "bank"},
		{AccountId: 12, Name: "微信零钱", Kind: "wallet"},
		{AccountId: 14, Name: "支付宝余额", Kind: "wallet"},
		{AccountId: 15, Name: "招行信用卡", Kind: "credit"},
	}
}

func TestResolveFundingComponents(t *testing.T) {
	accounts := fundingTestAccounts()

	row := &ParsedRow{AmountMinor: -2200, Description: "巷口面馆", PaymentParts: []*PaymentPart{{AccountHint: "零钱"}}}
	components, reason := ResolveFundingComponents(row, 12, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 1)
	assert.Equal(t, int64(12), components[0].AccountId)
	assert.Equal(t, int64(-2200), components[0].AmountMinor)

	row = &ParsedRow{AmountMinor: -3500, Description: "社区超市", PaymentParts: []*PaymentPart{{AccountHint: "招商银行储蓄卡(1234)"}}}
	components, reason = ResolveFundingComponents(row, 12, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 1)
	assert.Equal(t, int64(11), components[0].AccountId)
	assert.Equal(t, int64(-3500), components[0].AmountMinor)

	row = &ParsedRow{AmountMinor: -7500, Description: "青禾百货", PaymentParts: []*PaymentPart{
		{AccountHint: "招商银行储蓄卡(1234)", AmountMinor: 5000},
		{AccountHint: "零钱", AmountMinor: 2500},
	}}
	components, reason = ResolveFundingComponents(row, 12, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 2)
	assert.Equal(t, int64(11), components[0].AccountId)
	assert.Equal(t, int64(-5000), components[0].AmountMinor)
	assert.Equal(t, int64(12), components[1].AccountId)
	assert.Equal(t, int64(-2500), components[1].AmountMinor)

	row = &ParsedRow{AmountMinor: -7500, Description: "组合", PaymentParts: []*PaymentPart{
		{AccountHint: "招商银行储蓄卡(1234)", AmountMinor: 5000},
		{AccountHint: "零钱", AmountMinor: 2000},
	}}
	_, reason = ResolveFundingComponents(row, 12, accounts)
	assert.Contains(t, reason, "合计")

	row = &ParsedRow{AmountMinor: -1000, Description: "未知卡", PaymentParts: []*PaymentPart{{AccountHint: "某银行储蓄卡(9999)"}}}
	_, reason = ResolveFundingComponents(row, 12, accounts)
	assert.Contains(t, reason, "无法确定出资账户")

	row = &ParsedRow{AmountMinor: -1000, Description: "无提示"}
	components, reason = ResolveFundingComponents(row, 11, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 1)
	assert.Equal(t, int64(11), components[0].AccountId)

	row = &ParsedRow{AmountMinor: -7500, Description: "多份无金额", PaymentParts: []*PaymentPart{
		{AccountHint: "招行储蓄卡"}, {AccountHint: "零钱"},
	}}
	_, reason = ResolveFundingComponents(row, 12, accounts)
	assert.Contains(t, reason, "缺少出资分项金额")
}

func TestMerchantsSimilar(t *testing.T) {
	assert.True(t, MerchantsSimilar("青禾百货-储蓄卡出资", "青禾百货退款"))
	assert.True(t, MerchantsSimilar("远行车票", "车票退款"))
	assert.False(t, MerchantsSimilar("某商家 原路退款", "山间书店 图书"))
	assert.False(t, MerchantsSimilar("", "车票退款"))
}
