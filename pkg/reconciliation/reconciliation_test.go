package reconciliation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAmountMinor(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
		err      bool
	}{
		{"50.00", 5000, false},
		{"-50.00", -5000, false},
		{"¥1,234.50", 123450, false},
		{"-140", -14000, false},
		{"0.00", 0, false},
		{"1.234", 0, true},
		{"abc", 0, true},
		{"", 0, true},
	}
	for _, item := range tests {
		actual, err := ParseAmountMinor(item.input)
		if item.err {
			assert.Error(t, err, item.input)
			continue
		}
		require.NoError(t, err, item.input)
		assert.Equal(t, item.expected, actual, item.input)
	}
	assert.Equal(t, "-50.00", FormatMinor(-5000))
	assert.Equal(t, "1234.50", FormatMinor(123450))
}

func TestComputeCoverageDoesNotAssumeEndOfMonth(t *testing.T) {
	ranges := []CoverageRange{
		{AccountId: 11, Start: "2026-12-01", End: "2026-12-20", RowCount: 3},
	}
	coverage := ComputeCoverage("2026-12", 11, ranges)
	assert.Equal(t, "partial", coverage.Status)
	assert.Equal(t, [][2]int{{21, 31}}, coverage.Gaps)
	assert.Equal(t, 20, coverage.CoveredDays)

	complete := ComputeCoverage("2026-12", 11, []CoverageRange{
		{AccountId: 11, Start: "2026-12-01", End: "2026-12-31", RowCount: 1},
	})
	assert.Equal(t, "complete", complete.Status)
	assert.Empty(t, complete.Gaps)

	zero := ComputeCoverage("2026-12", 11, []CoverageRange{
		{AccountId: 11, Start: "2026-12-01", End: "2026-12-31", RowCount: 0},
	})
	assert.Equal(t, "confirmed_zero", zero.Status)

	missing := ComputeCoverage("2026-12", 11, nil)
	assert.Equal(t, "missing", missing.Status)
	assert.Equal(t, [][2]int{{1, 31}}, missing.Gaps)
}

func TestDecideGroup(t *testing.T) {
	row := &ParsedRow{BookDay: "2026-12-15", AmountMinor: -2200, Description: "巷口面馆"}
	exact := DecideGroup(FileRow{Row: row, AccountId: 12}, nil, []*NativeCandidate{
		{TransactionId: 1, AccountId: 12, BookDay: "2026-12-15", Amount: -2200, Description: "巷口面馆"},
	})
	assert.Equal(t, GroupMerge, exact.Group)
	assert.Equal(t, []string{"1"}, exact.MatchedTransactionIds)

	conflict := DecideGroup(FileRow{Row: row, AccountId: 12}, nil, []*NativeCandidate{
		{TransactionId: 1, AccountId: 12, BookDay: "2026-12-15", Amount: -1600, Description: "巷口面馆"},
	})
	assert.Equal(t, GroupQuestion, conflict.Group)

	owned := DecideGroup(FileRow{Row: row, AccountId: 12}, nil, []*NativeCandidate{
		{TransactionId: 1, AccountId: 12, BookDay: "2026-12-15", Amount: -2200, Description: "巷口面馆", OwnedByReconcile: true},
	})
	assert.Equal(t, GroupNew, owned.Group)

	existing := DecideGroup(FileRow{Row: row, AccountId: 12}, &ExistingPosting{Amount: -2200, TransactionIds: []string{"1"}}, nil)
	assert.Equal(t, GroupIgnore, existing.Group)

	closed := &ParsedRow{BookDay: "2026-12-15", AmountMinor: 0, DeclaredClosed: true, Role: "zero"}
	assert.Equal(t, GroupIgnore, DecideGroup(FileRow{Row: closed, AccountId: 12}, nil, nil).Group)
}

func TestBuildSourceKeyStableAndOccurrenceAware(t *testing.T) {
	row := &ParsedRow{BookDay: "2026-12-15", AmountMinor: -1000, Description: "same", ExternalId: ""}
	first := BuildSourceKey(SourceKindSavings, 11, row, 1)
	second := BuildSourceKey(SourceKindSavings, 11, row, 2)
	assert.NotEqual(t, first, second)
	again := BuildSourceKey(SourceKindSavings, 11, row, 1)
	assert.Equal(t, first, again)

	platformRow := &ParsedRow{BookDay: "2026-12-15", AmountMinor: -1000, Description: "same", ExternalId: "ORDER-1"}
	assert.Equal(t, BuildSourceKey(SourceKindWechat, 12, platformRow, 1), BuildSourceKey(SourceKindWechat, 12, platformRow, 2))

	// A stable order id keeps its identity when amount, day or description changes.
	changed := &ParsedRow{BookDay: "2026-12-16", AmountMinor: -1900, Description: "changed", ExternalId: "ORDER-1"}
	assert.Equal(t, BuildSourceKey(SourceKindWechat, 12, platformRow, 1), BuildSourceKey(SourceKindWechat, 12, changed, 1))
	refundRow := &ParsedRow{BookDay: "2026-12-16", AmountMinor: 500, Description: "refund", ExternalId: "ORDER-1", IsRefund: true}
	assert.NotEqual(t, BuildSourceKey(SourceKindWechat, 12, platformRow, 1), BuildSourceKey(SourceKindWechat, 12, refundRow, 1))

	// Bank rows use the running balance to separate same-day equal rows.
	balanceA := int64(99000)
	balanceB := int64(98000)
	bankA := &ParsedRow{BookDay: "2026-12-15", AmountMinor: -1000, Description: "same", BalanceAfter: &balanceA}
	bankB := &ParsedRow{BookDay: "2026-12-15", AmountMinor: -1000, Description: "same", BalanceAfter: &balanceB}
	assert.NotEqual(t, BuildSourceKey(SourceKindSavings, 11, bankA, 1), BuildSourceKey(SourceKindSavings, 11, bankB, 1))
	renamed := &ParsedRow{BookDay: "2026-12-15", AmountMinor: -1000, Description: "renamed", BalanceAfter: &balanceA}
	assert.Equal(t, BuildSourceKey(SourceKindSavings, 11, bankA, 1), BuildSourceKey(SourceKindSavings, 11, renamed, 1))
}

func TestValidateFileRange(t *testing.T) {
	assert.True(t, ValidateFileRange("2026-12-01", "2026-12-31"))
	assert.False(t, ValidateFileRange("2026-12-31", "2026-12-01"))
	assert.False(t, ValidateFileRange("2026-12-32", "2026-12-31"))
	assert.False(t, ValidateFileRange("2026-12-1", "2026-12-31"))
}
