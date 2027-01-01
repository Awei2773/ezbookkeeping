// Package reconciliation contains pure multi-source reconciliation logic.
// It must not import pkg/services; inputs are snapshots and outputs are plans.
package reconciliation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Source kinds understood by the reconciliation workspace.
const (
	SourceKindSavings = "savings"
	SourceKindCard    = "card"
	SourceKindWechat  = "wechat"
	SourceKindAlipay  = "alipay"
)

// ValidSourceKinds lists every supported source kind.
var ValidSourceKinds = []string{SourceKindSavings, SourceKindCard, SourceKindWechat, SourceKindAlipay}

// IsValidSourceKind reports whether kind is a supported source kind.
func IsValidSourceKind(kind string) bool {
	for _, k := range ValidSourceKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// InferSourceKind guesses a source kind from a file name.
func InferSourceKind(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "微信") || strings.Contains(lower, "wechat"):
		return SourceKindWechat
	case strings.Contains(lower, "支付宝") || strings.Contains(lower, "alipay"):
		return SourceKindAlipay
	case strings.Contains(lower, "信用卡") || strings.Contains(lower, "credit"):
		return SourceKindCard
	case strings.Contains(lower, "储蓄") || strings.Contains(lower, "招行") || strings.Contains(lower, "bank"):
		return SourceKindSavings
	default:
		return ""
	}
}

// ParseError is a parsing error carrying an optional source location.
type ParseError struct {
	Message string
	Locator string
}

// Error implements error.
func (e *ParseError) Error() string {
	if e.Locator != "" {
		return fmt.Sprintf("%s (%s)", e.Message, e.Locator)
	}
	return e.Message
}

// NewParseError creates a ParseError.
func NewParseError(message string, locator string) *ParseError {
	return &ParseError{Message: message, Locator: locator}
}

// PaymentPart is one funding component of a platform transaction.
type PaymentPart struct {
	AccountHint    string // e.g. 零钱 / 招商银行储蓄卡(1234)
	AmountMinor    int64
	AmountDeclared bool // true when the statement explicitly listed a component amount
}

// ParsedRow is one normalized source row.
type ParsedRow struct {
	Source       string // savings / card / wechat / alipay
	Ordinal      int    // 1-based row ordinal in the file
	Locator      string // page/row locator for error messages
	ExternalId   string // stable platform order id, if any
	Role         string // expense / income / transfer / zero
	Type         string // source transaction type/summary, e.g. 微信红包-退款 / 快捷支付
	AmountMinor  int64  // signed amount: expense negative, income positive
	Currency     string
	BookDay      string // YYYY-MM-DD
	TimeUnix     int64  // occurrence timestamp (noon placeholder when date-only)
	DateOnly     bool
	BalanceAfter *int64
	Name         string // concise display title: counterparty / merchant / transaction summary
	Description  string
	Status       string
	PaymentParts []*PaymentPart
	// PaymentPartsInvalid records that a funding clause was present but could not
	// be parsed safely. Callers must send the row to manual review instead of
	// falling back to the platform wallet.
	PaymentPartsInvalid bool
	DeclaredClosed      bool
	IsRefund            bool
	RelatedExternalId   string
}

// CleanDisplayValue normalizes empty placeholders commonly emitted by bill exports.
// A single slash or dash is treated as an empty field, while slashes inside real
// merchant names are preserved.
func CleanDisplayValue(value string) string {
	trimmed := strings.TrimSpace(value)
	switch trimmed {
	case "", "/", "／", "-", "—", "–", "N/A", "n/a":
		return ""
	}
	return trimmed
}

// JoinDisplayParts joins non-empty display fields with a middle dot and removes
// repeated values. It is shared by all source adapters so the persisted event model
// uses the same display contract.
func JoinDisplayParts(parts ...string) string {
	result := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		cleaned := CleanDisplayValue(part)
		if cleaned == "" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		result = append(result, cleaned)
	}
	return strings.Join(result, " · ")
}

// FullText returns the complete normalized text used for matching, category
// inference and similarity checks. Name and Description are the presentation
// fields; business logic should use this combined representation.
func (r *ParsedRow) FullText() string {
	if r == nil {
		return ""
	}
	name := strings.TrimSpace(r.Name)
	description := strings.TrimSpace(r.Description)
	if name == "" {
		return description
	}
	if description == "" || description == name {
		return name
	}
	return name + " " + description
}

// SetDisplay assigns the normalized display name and supplemental description.
// Details equal to the name or empty placeholders are dropped so the presentation
// layer never shows the same text twice.
func (r *ParsedRow) SetDisplay(name string, details ...string) {
	if r == nil {
		return
	}
	r.Name = CleanDisplayValue(name)
	filtered := make([]string, 0, len(details))
	for _, detail := range details {
		cleaned := CleanDisplayValue(detail)
		if cleaned == "" || cleaned == r.Name {
			continue
		}
		filtered = append(filtered, cleaned)
	}
	r.Description = JoinDisplayParts(filtered...)
}

// SourceDisplayName returns the user-facing fallback label for a source kind.
func SourceDisplayName(kind string) string {
	switch kind {
	case SourceKindWechat:
		return "微信支付"
	case SourceKindAlipay:
		return "支付宝"
	case SourceKindSavings:
		return "招商银行储蓄卡"
	case SourceKindCard:
		return "招商银行信用卡"
	default:
		return "交易记录"
	}
}

// RefundFallbackName returns a readable title when a refund row has no
// counterparty name and cannot be linked to its original transaction.
func RefundFallbackName(row *ParsedRow, source string) string {
	transactionType := ""
	if row != nil {
		transactionType = strings.TrimSpace(row.Type)
	}
	switch {
	case strings.Contains(transactionType, "红包"):
		return "微信红包退款"
	case strings.Contains(transactionType, "转账"):
		if source == SourceKindWechat {
			return "微信转账退款"
		}
		return "转账退款"
	case source == SourceKindWechat:
		return "微信支付退款"
	case source == SourceKindAlipay:
		return "支付宝退款"
	case source == SourceKindSavings:
		return "招商银行储蓄卡退款"
	case source == SourceKindCard:
		return "招商银行信用卡退款"
	default:
		return "退款"
	}
}

// ParsedFile is the normalized parse result of one uploaded file.
type ParsedFile struct {
	Kind               string
	Template           string
	Pages              int
	DeclaredRangeStart string
	DeclaredRangeEnd   string
	RangeStart         string
	RangeEnd           string
	Rows               []*ParsedRow
	TotalMinor         int64
	Metadata           map[string]string
}

// FileRow is a preview input row after account resolution.
type FileRow struct {
	Row       *ParsedRow
	AccountId int64
	SourceKey string
}

// ExistingPosting describes an already committed reconciliation event.
type ExistingPosting struct {
	EventId        string
	SourceKey      string
	AccountId      int64
	Amount         int64
	BookDay        string
	TransactionIds []string
}

// NativeCandidate describes an existing native transaction that may match a row.
type NativeCandidate struct {
	TransactionId    int64
	AccountId        int64
	BookDay          string
	Amount           int64
	Description      string
	OwnedByReconcile bool
}

// GroupingDecision is the preview group decision for one source row.
type GroupingDecision struct {
	Group                 string
	Reason                string
	MatchedTransactionIds []string
	MatchedPosting        *ExistingPosting
}

// Group names.
const (
	GroupNew      = "new"
	GroupMerge    = "merge"
	GroupQuestion = "question"
	GroupIgnore   = "ignore"
)

// DecideGroup classifies a source row into one of the four preview groups.
func DecideGroup(row FileRow, existing *ExistingPosting, candidates []*NativeCandidate) GroupingDecision {
	if row.Row == nil {
		return GroupingDecision{Group: GroupIgnore, Reason: "缺少解析记录"}
	}
	if existing != nil {
		if existing.Amount == row.Row.AmountMinor {
			return GroupingDecision{Group: GroupIgnore, Reason: "该流水已入账，不重复导入", MatchedPosting: existing, MatchedTransactionIds: existing.TransactionIds}
		}
		return GroupingDecision{Group: GroupQuestion, Reason: "同一流水此前按不同金额入账，需人工裁决", MatchedPosting: existing, MatchedTransactionIds: existing.TransactionIds}
	}
	if row.Row.DeclaredClosed || row.Row.Role == "zero" || row.Row.AmountMinor == 0 {
		return GroupingDecision{Group: GroupIgnore, Reason: "关闭或不计收支记录，无资金变化"}
	}

	exactMatches := make([]*NativeCandidate, 0)
	conflicts := make([]*NativeCandidate, 0)
	for _, candidate := range candidates {
		if candidate == nil || candidate.OwnedByReconcile || candidate.AccountId != row.AccountId || candidate.BookDay != row.Row.BookDay {
			continue
		}
		if candidate.Amount == row.Row.AmountMinor {
			exactMatches = append(exactMatches, candidate)
			continue
		}
		if sameDescription(candidate.Description, row.Row.FullText()) {
			conflicts = append(conflicts, candidate)
		}
	}

	if len(exactMatches) == 1 {
		return GroupingDecision{
			Group:                 GroupMerge,
			Reason:                "已存在同账户、同日期、同金额交易，仅补证",
			MatchedTransactionIds: []string{strconv.FormatInt(exactMatches[0].TransactionId, 10)},
		}
	}
	if len(exactMatches) > 1 {
		ids := make([]string, 0, len(exactMatches))
		for _, candidate := range exactMatches {
			ids = append(ids, strconv.FormatInt(candidate.TransactionId, 10))
		}
		return GroupingDecision{Group: GroupQuestion, Reason: "存在多笔同额候选交易，无法自动决定合并对象", MatchedTransactionIds: ids}
	}
	if len(conflicts) == 1 {
		return GroupingDecision{
			Group:                 GroupQuestion,
			Reason:                "已有同商户交易但金额不一致，保留原账等待裁决",
			MatchedTransactionIds: []string{strconv.FormatInt(conflicts[0].TransactionId, 10)},
		}
	}
	if len(conflicts) > 1 {
		return GroupingDecision{Group: GroupQuestion, Reason: "存在多笔同商户金额冲突候选"}
	}
	return GroupingDecision{Group: GroupNew, Reason: ""}
}

func sameDescription(left string, right string) bool {
	left = normalizeText(left)
	right = normalizeText(right)
	if left == "" || right == "" {
		return false
	}
	return left == right
}

func normalizeText(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Join(strings.Fields(value), " ")
	return strings.ToLower(value)
}

// BuildSourceKey builds a stable identity for a source row. occurrence distinguishes
// identical rows in one file while keeping overlap across files deduplicated.
func BuildSourceKey(kind string, accountId int64, row *ParsedRow, occurrence int) string {
	external := strings.TrimSpace(row.ExternalId)
	if external != "" {
		// A stable platform order id is the identity. Amount, date and display
		// text are evidence that may change between two exports of the same order;
		// they must not create a second identity. Refunds carry a distinct action.
		base := kind + "|" + external
		if row.IsRefund {
			base += "|refund"
		}
		return hashString(base)
	}
	// Bank/statement rows without a stable id are identified by account, day,
	// signed amount and the running balance when available. The balance keeps
	// same-day equal-amount rows distinct even when two partial files each hold
	// only one of them, while a changed merchant description does not create a
	// duplicate. Rows without a balance fall back to their full text.
	parts := []string{
		kind,
		strconv.FormatInt(accountId, 10),
		row.BookDay,
		strconv.FormatInt(row.AmountMinor, 10),
	}
	if row.BalanceAfter != nil {
		parts = append(parts, "bal", strconv.FormatInt(*row.BalanceAfter, 10))
	} else {
		parts = append(parts, strings.TrimSpace(row.FullText()))
	}
	if strings.TrimSpace(row.Currency) != "" {
		parts = append(parts, strings.TrimSpace(row.Currency))
	}
	if row.IsRefund {
		parts = append(parts, "refund")
	}
	return hashString(strings.Join(parts, "|") + "|" + strconv.Itoa(occurrence))
}

func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}

// ParseAmountMinor converts a decimal amount string to integer minor units.
// It rejects values with more than two fraction digits.
func ParseAmountMinor(value string) (int64, error) {
	original := strings.TrimSpace(value)
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, ",", "")
	value = strings.ReplaceAll(value, "，", "")
	value = strings.ReplaceAll(value, "¥", "")
	value = strings.ReplaceAll(value, "￥", "")
	value = strings.ReplaceAll(value, " ", "")
	if value == "" {
		return 0, errors.New("empty amount")
	}
	negative := false
	if strings.HasPrefix(value, "-") {
		negative = true
		value = value[1:]
	} else if strings.HasPrefix(value, "+") {
		value = value[1:]
	}
	if value == "" {
		return 0, errors.New("invalid amount")
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid amount %q", original)
	}
	integerPart := parts[0]
	if integerPart == "" {
		integerPart = "0"
	}
	for _, r := range integerPart {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid amount %q", original)
		}
	}
	fractionPart := ""
	if len(parts) == 2 {
		fractionPart = parts[1]
		if len(fractionPart) == 0 || len(fractionPart) > 2 {
			return 0, fmt.Errorf("invalid amount %q", original)
		}
		for _, r := range fractionPart {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("invalid amount %q", original)
			}
		}
		for len(fractionPart) < 2 {
			fractionPart += "0"
		}
	} else {
		fractionPart = "00"
	}
	whole, err := strconv.ParseInt(integerPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q", original)
	}
	frac, err := strconv.ParseInt(fractionPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q", original)
	}
	minor, err := safeMinor(whole, frac)
	if err != nil {
		return 0, fmt.Errorf("amount overflow %q", original)
	}
	if negative {
		minor = -minor
	}
	return minor, nil
}

func safeMinor(whole int64, frac int64) (int64, error) {
	if whole > (1<<62)/100 {
		return 0, errors.New("overflow")
	}
	return whole*100 + frac, nil
}

// FormatMinor formats minor units as a decimal string with two fraction digits.
func FormatMinor(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}

// IsValidDate reports whether value is a strict YYYY-MM-DD calendar date.
func IsValidDate(value string) bool {
	if len(value) != 10 {
		return false
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return false
	}
	return parsed.Format("2006-01-02") == value
}

// IsValidPeriod reports whether value is YYYY-MM.
func IsValidPeriod(value string) bool {
	if len(value) != 7 {
		return false
	}
	_, err := time.Parse("2006-01", value)
	return err == nil
}

// ValidateFileRange validates operator supplied range values.
func ValidateFileRange(start string, end string) bool {
	return IsValidDate(start) && IsValidDate(end) && start <= end
}

// DaysInMonth returns the number of days in a YYYY-MM period, or 0 for invalid input.
func DaysInMonth(period string) int {
	if !IsValidPeriod(period) {
		return 0
	}
	parsed, err := time.Parse("2006-01", period)
	if err != nil {
		return 0
	}
	return time.Date(parsed.Year(), parsed.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// PeriodDate returns the YYYY-MM-DD date for a day number inside a period.
func PeriodDate(period string, day int) string {
	if !IsValidPeriod(period) {
		return ""
	}
	return fmt.Sprintf("%s-%02d", period, day)
}

// DateAtNoonUnix converts a date string to Unix seconds at 12:00 +08:00.
func DateAtNoonUnix(date string) int64 {
	parsed, err := time.ParseInLocation("2006-01-02", date, time.FixedZone("CST", 8*3600))
	if err != nil {
		return 0
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 12, 0, 0, 0, time.FixedZone("CST", 8*3600)).Unix()
}

// CoverageRange is one piece of date evidence for an account.
type CoverageRange struct {
	AccountId int64
	Start     string
	End       string
	RowCount  int
}

// CoverageResult is the coverage status and missing day ranges of an account in a period.
type CoverageResult struct {
	Status      string
	Gaps        [][2]int
	CoveredDays int
}

// ComputeCoverage derives coverage strictly from date evidence.
func ComputeCoverage(period string, accountId int64, ranges []CoverageRange) CoverageResult {
	days := DaysInMonth(period)
	result := CoverageResult{Status: "missing"}
	if days == 0 {
		return result
	}
	covered := make([]bool, days+1)
	hasRange := false
	hasRows := false
	periodStart := period + "-01"
	periodEnd := fmt.Sprintf("%s-%02d", period, days)
	for _, r := range ranges {
		if r.AccountId != accountId || !IsValidDate(r.Start) || !IsValidDate(r.End) || r.Start > r.End {
			continue
		}
		if r.End < periodStart || r.Start > periodEnd {
			continue
		}
		hasRange = true
		if r.RowCount > 0 {
			hasRows = true
		}
		start := r.Start
		if start < periodStart {
			start = periodStart
		}
		end := r.End
		if end > periodEnd {
			end = periodEnd
		}
		for day := 1; day <= days; day++ {
			value := fmt.Sprintf("%s-%02d", period, day)
			if value >= start && value <= end {
				covered[day] = true
			}
		}
	}
	gapStart := 0
	for day := 1; day <= days+1; day++ {
		missing := day <= days && !covered[day]
		if missing && gapStart == 0 {
			gapStart = day
		}
		if !missing && gapStart != 0 {
			result.Gaps = append(result.Gaps, [2]int{gapStart, day - 1})
			gapStart = 0
		}
	}
	for day := 1; day <= days; day++ {
		if covered[day] {
			result.CoveredDays++
		}
	}
	if !hasRange {
		result.Status = "missing"
	} else if len(result.Gaps) == 0 {
		if hasRows {
			result.Status = "complete"
		} else {
			result.Status = "confirmed_zero"
		}
	} else {
		result.Status = "partial"
	}
	return result
}

// SortedCandidateDays returns sorted distinct days from candidates.
func SortedCandidateDays(days map[string]bool) []string {
	result := make([]string, 0, len(days))
	for day := range days {
		result = append(result, day)
	}
	sort.Strings(result)
	return result
}
