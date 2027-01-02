package reconciliation

import (
	"fmt"
	"strings"
)

// FundingAccount describes a candidate native account for resolving payment hints.
type FundingAccount struct {
	AccountId int64
	Name      string
	Kind      string // bank / wallet / credit / investment / other
}

// FundingComponent is one resolved funding share of a source row.
type FundingComponent struct {
	AccountId   int64
	AmountMinor int64
	Description string
}

var fundingBankAliases = map[string][]string{
	"招商银行": {"招商", "招行"},
	"工商银行": {"工商", "工行"},
	"建设银行": {"建设", "建行"},
	"农业银行": {"农业", "农行"},
	"中国银行": {"中国银行", "中行"},
	"交通银行": {"交通", "交行"},
	"邮储银行": {"邮储", "邮政"},
	"浦发银行": {"浦发"},
	"中信银行": {"中信"},
	"民生银行": {"民生"},
	"光大银行": {"光大"},
	"华夏银行": {"华夏"},
	"平安银行": {"平安"},
	"兴业银行": {"兴业"},
	"广发银行": {"广发"},
}

func normalizeFundingHint(hint string) string {
	hint = strings.TrimSpace(hint)
	hint = strings.ReplaceAll(hint, "（", "(")
	hint = strings.ReplaceAll(hint, "）", ")")
	hint = strings.ReplaceAll(hint, " ", "")
	return hint
}

func resolveFundingHint(hint string, accounts []FundingAccount) (int64, string) {
	normalized := normalizeFundingHint(hint)
	if normalized == "" {
		return 0, "缺少出资方式"
	}
	if strings.Contains(normalized, "零钱") {
		return matchKindFundingAccount(accounts, "wallet", []string{"微信", "零钱"})
	}
	if strings.Contains(normalized, "余额") {
		if strings.Contains(normalized, "余额宝") {
			return matchNamedFundingAccount(accounts, "余额宝", "wallet", "investment")
		}
		if strings.Contains(normalized, "花呗") {
			return matchNamedFundingAccount(accounts, "花呗", "wallet", "credit")
		}
		return matchKindFundingAccount(accounts, "wallet", []string{"支付宝", "余额"})
	}
	if strings.Contains(normalized, "花呗") || strings.Contains(normalized, "借呗") {
		return matchNamedFundingAccount(accounts, normalized, "wallet", "credit")
	}
	isCredit := strings.Contains(normalized, "信用卡")
	kind := "bank"
	if isCredit {
		kind = "credit"
	}
	aliases := make([]string, 0)
	for bankName, bankAliases := range fundingBankAliases {
		if strings.Contains(normalized, bankName) || strings.Contains(normalized, strings.TrimSuffix(bankName, "银行")) {
			aliases = append(aliases, bankAliases...)
			break
		}
	}
	if len(aliases) > 0 {
		return matchKindFundingAccount(accounts, kind, aliases)
	}
	if strings.Contains(normalized, "银行") || strings.Contains(normalized, "储蓄卡") || strings.Contains(normalized, "借记卡") || isCredit {
		// Unknown bank name: only allow a unique account that literally contains the
		// bank hint; never guess between multiple bank accounts.
		return matchKindFundingAccount(accounts, kind, []string{normalized})
	}
	return matchNamedFundingAccount(accounts, normalized, "bank", "wallet", "credit", "investment")
}

func matchKindFundingAccount(accounts []FundingAccount, kind string, keywords []string) (int64, string) {
	matched := make([]FundingAccount, 0)
	for _, account := range accounts {
		if kind != "" && account.Kind != kind {
			continue
		}
		for _, keyword := range keywords {
			if keyword != "" && strings.Contains(account.Name, keyword) {
				matched = append(matched, account)
				break
			}
		}
	}
	if len(matched) == 1 {
		return matched[0].AccountId, ""
	}
	if len(matched) > 1 {
		return 0, "出资账户存在多个候选，无法唯一确定"
	}
	return 0, "未找到出资方式对应的账户"
}

func matchNamedFundingAccount(accounts []FundingAccount, name string, kinds ...string) (int64, string) {
	exact := make([]FundingAccount, 0)
	fuzzy := make([]FundingAccount, 0)
	for _, account := range accounts {
		kindAllowed := len(kinds) == 0
		for _, kind := range kinds {
			if account.Kind == kind {
				kindAllowed = true
				break
			}
		}
		if !kindAllowed {
			continue
		}
		if account.Name == name {
			exact = append(exact, account)
		} else if strings.Contains(account.Name, name) || strings.Contains(name, account.Name) {
			fuzzy = append(fuzzy, account)
		}
	}
	if len(exact) == 1 {
		return exact[0].AccountId, ""
	}
	if len(exact) > 1 {
		return 0, "出资账户存在多个候选，无法唯一确定"
	}
	if len(fuzzy) == 1 {
		return fuzzy[0].AccountId, ""
	}
	if len(fuzzy) > 1 {
		return 0, "出资账户存在多个候选，无法唯一确定"
	}
	return 0, "未找到出资方式对应的账户"
}

// ResolveFundingComponents splits a parsed row into actual funding components.
// An empty reason means success. Rows without explicit payment hints fall back to
// the file's bound account. Any ambiguous or inconsistent hint is rejected rather
// than silently charged to the wrong account.
func ResolveFundingComponents(row *ParsedRow, defaultAccountId int64, accounts []FundingAccount) ([]*FundingComponent, string) {
	if row == nil {
		return nil, "缺少解析记录"
	}
	if row.PaymentPartsInvalid {
		return nil, "出资方式格式无法识别，无法确定实际出资账户"
	}
	if len(row.PaymentParts) == 0 {
		// Platform rows describe a payment channel, not the actual funding
		// account. Without a payment clause a wallet default would silently
		// charge the platform wallet even when a bank card paid. Incoming
		// ordinary platform rows are the exception: the statement says the
		// money arrived, and the bound platform account is the receiving
		// account. Refunds are excluded because their destination may be the
		// original funding account rather than the platform wallet.
		if row.Source == SourceKindWechat || row.Source == SourceKindAlipay {
			if row.Role == "income" && row.AmountMinor > 0 && !row.IsRefund {
				if defaultAccountId <= 0 {
					return nil, "未找到文件绑定的账户"
				}
				return []*FundingComponent{{
					AccountId:   defaultAccountId,
					AmountMinor: row.AmountMinor,
					Description: row.FullText(),
				}}, ""
			}
			return nil, "缺少出资方式，无法确定实际出资账户"
		}
		if defaultAccountId <= 0 {
			return nil, "未找到文件绑定的账户"
		}
		return []*FundingComponent{{
			AccountId:   defaultAccountId,
			AmountMinor: row.AmountMinor,
			Description: row.FullText(),
		}}, ""
	}
	parts := row.PaymentParts
	expectedTotal := absInt64(row.AmountMinor)
	if len(parts) > 1 {
		for _, part := range parts {
			if part == nil || !part.AmountDeclared || part.AmountMinor <= 0 {
				return nil, "组合支付缺少出资分项金额，无法拆分入账"
			}
		}
	}
	total := int64(0)
	components := make([]*FundingComponent, 0, len(parts))
	for _, part := range parts {
		if part == nil {
			return nil, "出资分项为空"
		}
		if part.AmountDeclared && part.AmountMinor <= 0 {
			return nil, "出资分项金额无效"
		}
		partAmount := part.AmountMinor
		if len(parts) == 1 && !part.AmountDeclared {
			partAmount = expectedTotal
		}
		total += partAmount
		accountId, reason := resolveFundingHint(part.AccountHint, accounts)
		if accountId <= 0 {
			return nil, fmt.Sprintf("无法确定出资账户 %q：%s", part.AccountHint, reason)
		}
		signedAmount := partAmount
		if row.AmountMinor < 0 {
			signedAmount = -partAmount
		}
		components = append(components, &FundingComponent{
			AccountId:   accountId,
			AmountMinor: signedAmount,
			Description: row.FullText(),
		})
	}
	if total != expectedTotal {
		return nil, "出资分项合计与交易金额不一致"
	}
	return components, ""
}

func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

var merchantNoiseTokens = []string{
	"原路退款", "原路退回", "退款成功", "部分退款", "退款", "储蓄卡出资", "信用卡出资", "零钱出资",
	"组合支付", "申购", "赎回",
}

// CanonicalMerchantName removes formatting and common refund/funding suffixes so
// that an original charge and its refund can be compared for a unique match.
func CanonicalMerchantName(value string) string {
	value = strings.TrimSpace(value)
	replacer := strings.NewReplacer(
		" ", "", "-", "", "—", "", "·", "", "\t", "", "\n", "",
		"：", "", ":", "", "，", "", ",", "", "、", "",
	)
	value = replacer.Replace(value)
	for _, noise := range merchantNoiseTokens {
		value = strings.ReplaceAll(value, noise, "")
	}
	return strings.ToLower(value)
}

// MerchantsSimilar reports whether two source descriptions likely refer to the same merchant.
func MerchantsSimilar(left string, right string) bool {
	a := CanonicalMerchantName(left)
	b := CanonicalMerchantName(right)
	if a == "" || b == "" {
		return false
	}
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return true
	}
	ar := []rune(a)
	br := []rune(b)
	for i := 0; i < len(ar); i++ {
		for j := 0; j < len(br); j++ {
			length := 0
			for i+length < len(ar) && j+length < len(br) && ar[i+length] == br[j+length] {
				length++
			}
			if length >= 2 {
				return true
			}
		}
	}
	return false
}
