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
		{AccountHint: "招商银行储蓄卡(1234)", AmountMinor: 5000, AmountDeclared: true},
		{AccountHint: "零钱", AmountMinor: 2500, AmountDeclared: true},
	}}
	components, reason = ResolveFundingComponents(row, 12, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 2)
	assert.Equal(t, int64(11), components[0].AccountId)
	assert.Equal(t, int64(-5000), components[0].AmountMinor)
	assert.Equal(t, int64(12), components[1].AccountId)
	assert.Equal(t, int64(-2500), components[1].AmountMinor)

	row = &ParsedRow{AmountMinor: -7500, Description: "组合", PaymentParts: []*PaymentPart{
		{AccountHint: "招商银行储蓄卡(1234)", AmountMinor: 5000, AmountDeclared: true},
		{AccountHint: "零钱", AmountMinor: 2000, AmountDeclared: true},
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

	row = &ParsedRow{Source: SourceKindAlipay, AmountMinor: -1000, Description: "无付款方式"}
	_, reason = ResolveFundingComponents(row, 14, accounts)
	assert.Contains(t, reason, "缺少出资方式")

	row = &ParsedRow{Source: SourceKindWechat, Role: "income", AmountMinor: 1000, Description: "微信普通收入"}
	components, reason = ResolveFundingComponents(row, 12, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 1)
	assert.Equal(t, int64(12), components[0].AccountId)
	assert.Equal(t, int64(1000), components[0].AmountMinor)

	row = &ParsedRow{Source: SourceKindAlipay, Role: "income", AmountMinor: 500, Description: "支付宝普通收入"}
	components, reason = ResolveFundingComponents(row, 14, accounts)
	require.Empty(t, reason)
	require.Len(t, components, 1)
	assert.Equal(t, int64(14), components[0].AccountId)
	assert.Equal(t, int64(500), components[0].AmountMinor)

	row = &ParsedRow{Source: SourceKindAlipay, Role: "income", AmountMinor: 500, IsRefund: true, Description: "退款收入"}
	_, reason = ResolveFundingComponents(row, 14, accounts)
	assert.Contains(t, reason, "缺少出资方式")

	row = &ParsedRow{Source: SourceKindAlipay, Role: "expense", AmountMinor: -500, Description: "支出无付款方式"}
	_, reason = ResolveFundingComponents(row, 14, accounts)
	assert.Contains(t, reason, "缺少出资方式")

	row = &ParsedRow{Source: SourceKindWechat, Role: "income", AmountMinor: 1000, Description: "未绑定账户"}
	_, reason = ResolveFundingComponents(row, 0, accounts)
	assert.Contains(t, reason, "未找到文件绑定的账户")

	row = &ParsedRow{Source: SourceKindWechat, Role: "income", AmountMinor: 1000, Description: "异常格式", PaymentPartsInvalid: true}
	_, reason = ResolveFundingComponents(row, 12, accounts)
	assert.Contains(t, reason, "出资方式格式无法识别")

	row = &ParsedRow{Source: SourceKindAlipay, AmountMinor: -1000, Description: "格式错误", PaymentPartsInvalid: true}
	_, reason = ResolveFundingComponents(row, 14, accounts)
	assert.Contains(t, reason, "出资方式格式无法识别")

	row = &ParsedRow{Source: SourceKindAlipay, AmountMinor: -1000, Description: "显式零金额", PaymentParts: []*PaymentPart{
		{AccountHint: "余额", AmountMinor: 0, AmountDeclared: true},
	}}
	_, reason = ResolveFundingComponents(row, 14, accounts)
	assert.Contains(t, reason, "出资分项金额无效")

	cashNamedBalance := []FundingAccount{{AccountId: 99, Name: "余额宝备用金", Kind: "other"}}
	row = &ParsedRow{Source: SourceKindAlipay, AmountMinor: -1000, Description: "现金名称", PaymentParts: []*PaymentPart{
		{AccountHint: "余额宝"},
	}}
	_, reason = ResolveFundingComponents(row, 14, cashNamedBalance)
	assert.Contains(t, reason, "无法确定出资账户")

	bankAndCredit := []FundingAccount{
		{AccountId: 1, Name: "招行", Kind: "bank"},
		{AccountId: 2, Name: "招行信用卡", Kind: "credit"},
		{AccountId: 3, Name: "招行现金", Kind: "other"},
	}
	row = &ParsedRow{Source: SourceKindAlipay, AmountMinor: -1000, Description: "银行简称", PaymentParts: []*PaymentPart{
		{AccountHint: "招行"},
	}}
	components, reason = ResolveFundingComponents(row, 14, bankAndCredit)
	assert.Empty(t, reason)
	require.Len(t, components, 1)
	assert.Equal(t, int64(1), components[0].AccountId)
}

func TestMerchantsSimilar(t *testing.T) {
	assert.True(t, MerchantsSimilar("青禾百货-储蓄卡出资", "青禾百货退款"))
	assert.True(t, MerchantsSimilar("远行车票", "车票退款"))
	assert.False(t, MerchantsSimilar("某商家 原路退款", "山间书店 图书"))
	assert.False(t, MerchantsSimilar("", "车票退款"))
}
