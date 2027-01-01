package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func TestInvestmentTransferDirectionCashManagementProducts(t *testing.T) {
	testCases := []struct {
		name        string
		rowType     string
		displayName string
		description string
		amount      int64
		isRefund    bool
		want        string
	}{
		{name: "朝朝宝转出", rowType: "朝朝宝转出", displayName: "快赎投资", description: "朝朝宝转出 · 朝朝宝", amount: 10000, want: "in"},
		{name: "朝朝宝转入", rowType: "朝朝宝转入", amount: -10000, want: "out"},
		{name: "朝朝宝转入正金额", rowType: "朝朝宝转入", amount: 10000, want: "invalid"},
		{name: "朝朝宝转出负金额", rowType: "朝朝宝转出", amount: -10000, want: "invalid"},
		{name: "朝朝盈2号转出", rowType: "朝朝盈 2 号转出", amount: 2000, want: "in"},
		{name: "朝朝盈2号转入", rowType: "朝朝盈2号转入", amount: -2000, want: "out"},
		{name: "朝朝宝快赎", rowType: "朝朝宝快赎投资", amount: 500, want: "in"},
		{name: "普通转账", rowType: "转账", displayName: "转入", amount: 500, want: ""},
		{name: "基金快速赎回", rowType: "基金快速赎回", amount: 500, want: "in"},
		{name: "基金申购", rowType: "基金申购", amount: -500, want: "out"},
		{name: "手续费排除", rowType: "朝朝宝转出", displayName: "手续费", amount: -1, want: ""},
		{name: "退款排除", rowType: "朝朝宝转出", amount: 500, isRefund: true, want: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			row := &rc.ParsedRow{
				Type:        tc.rowType,
				Name:        tc.displayName,
				Description: tc.description,
				AmountMinor: tc.amount,
				IsRefund:    tc.isRefund,
			}
			assert.Equal(t, tc.want, investmentTransferDirection(row))
		})
	}
}

func TestResolveInvestmentAccountCashManagementProducts(t *testing.T) {
	accounts := []*models.Account{
		{AccountId: 21, Name: "朝朝宝", Category: models.ACCOUNT_CATEGORY_INVESTMENT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT},
		{AccountId: 22, Name: "朝朝盈 2 号", Category: models.ACCOUNT_CATEGORY_INVESTMENT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT},
		{AccountId: 23, Name: "天天基金", Category: models.ACCOUNT_CATEGORY_INVESTMENT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT},
	}

	row := &rc.ParsedRow{Type: "朝朝宝转出", Description: "朝朝宝转出 · 朝朝宝"}
	assert.Equal(t, int64(21), resolveInvestmentAccount(row, accounts, nil))

	row = &rc.ParsedRow{Type: "朝朝盈2号转入"}
	assert.Equal(t, int64(22), resolveInvestmentAccount(row, accounts, nil))

	row = &rc.ParsedRow{Type: "基金申购", Name: "017203"}
	assert.Equal(t, int64(0), resolveInvestmentAccount(row, accounts, nil))

	assert.Equal(t, int64(0), resolveInvestmentAccount(row, nil, nil))
}
