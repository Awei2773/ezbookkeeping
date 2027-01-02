package reconciliation

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func fixturePath(name string) string {
	return filepath.Join("..", "..", "..", "testdata", "reconciliation", "fixtures", name)
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(fixturePath(name))
	require.NoError(t, err)
	return data
}

func TestParseFourRealSourceFixtures(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pdftotext behavior differs on Windows")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}

	savings, err := ParseFile(rc.SourceKindSavings, "招行储蓄卡_2026-12.pdf", readFixture(t, "招行储蓄卡_2026-12.pdf"))
	require.NoError(t, err)
	assert.Contains(t, savings.Template, "招行储蓄卡")
	assert.Len(t, savings.Rows, 3)
	assert.Equal(t, "2026-12-01", savings.DeclaredRangeStart)
	assert.Equal(t, "2026-12-31", savings.DeclaredRangeEnd)
	assert.Equal(t, "2026-12-06", savings.RangeStart)
	assert.Equal(t, "2026-12-24", savings.RangeEnd)
	assert.Equal(t, int64(-11000), savings.TotalMinor)
	assert.Equal(t, int64(-5000), savings.Rows[0].AmountMinor)
	assert.Equal(t, int64(55000), *savings.Rows[0].BalanceAfter)
	assert.Equal(t, "expense", savings.Rows[0].Role)
	assert.Equal(t, "青禾百货-储蓄卡出资", savings.Rows[0].Name)
	assert.Empty(t, savings.Rows[0].Description)
	assert.Equal(t, int64(2000), savings.Rows[1].AmountMinor)
	assert.Equal(t, "income", savings.Rows[1].Role)

	card, err := ParseFile(rc.SourceKindCard, "招行信用卡_2026-12.pdf", readFixture(t, "招行信用卡_2026-12.pdf"))
	require.NoError(t, err)
	assert.Contains(t, card.Template, "招行信用卡")
	assert.Len(t, card.Rows, 2)
	assert.Equal(t, "2026-12-09", card.RangeStart)
	assert.Equal(t, "2026-12-19", card.RangeEnd)
	assert.Equal(t, int64(-9000), card.TotalMinor)
	assert.Equal(t, int64(-14000), card.Rows[0].AmountMinor)
	assert.Equal(t, "远行车票", card.Rows[0].Name)
	assert.Empty(t, card.Rows[0].Description)
	assert.Equal(t, int64(5000), card.Rows[1].AmountMinor)

	wechat, err := ParseFile(rc.SourceKindWechat, "微信支付_2026-12.xlsx", readFixture(t, "微信支付_2026-12.xlsx"))
	require.NoError(t, err)
	assert.Contains(t, wechat.Template, "微信支付")
	assert.Len(t, wechat.Rows, 3)
	assert.Equal(t, "2026-12-12", wechat.RangeStart)
	assert.Equal(t, "2026-12-20", wechat.RangeEnd)
	assert.Equal(t, "2026-12-01", wechat.DeclaredRangeStart)
	assert.Equal(t, int64(-2200), wechat.Rows[0].AmountMinor)
	assert.Equal(t, "WX4200001", wechat.Rows[0].ExternalId)
	assert.Equal(t, "2026-12-15", wechat.Rows[0].BookDay)
	assert.Equal(t, "巷口面馆", wechat.Rows[0].Name)
	assert.Equal(t, "工作午餐", wechat.Rows[0].Description)
	assert.False(t, wechat.Rows[0].DateOnly)
	assert.Equal(t, int64(0), wechat.Rows[1].AmountMinor)
	assert.True(t, wechat.Rows[1].DeclaredClosed)
	assert.Equal(t, int64(-3500), wechat.Rows[2].AmountMinor)

	alipay, err := ParseFile(rc.SourceKindAlipay, "支付宝_2026-12.csv", readFixture(t, "支付宝_2026-12.csv"))
	require.NoError(t, err)
	assert.Contains(t, alipay.Template, "支付宝")
	assert.Len(t, alipay.Rows, 2)
	assert.Equal(t, "2026-12-08", alipay.RangeStart)
	assert.Equal(t, "2026-12-20", alipay.RangeEnd)
	assert.Equal(t, int64(-1800), alipay.Rows[0].AmountMinor)
	assert.Equal(t, "ALI20261208001", alipay.Rows[0].ExternalId)
	assert.Equal(t, "山间书店", alipay.Rows[0].Name)
	assert.Equal(t, "图书", alipay.Rows[0].Description)
	assert.Equal(t, int64(2000), alipay.Rows[1].AmountMinor)
	assert.Equal(t, "income", alipay.Rows[1].Role)
}

func TestParseBankCsvMetadataMismatchIsolated(t *testing.T) {
	data := []byte("# synthetic\n交易笔数: 2\n支出合计: 10.00\ndate,description,amount,balance\n2026-12-01,test,-10.00,90.00\n")
	_, err := ParseFile(rc.SourceKindSavings, "savings.csv", data)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "笔数")
}

func TestParseInvalidFileRejected(t *testing.T) {
	_, err := ParseFile(rc.SourceKindSavings, "broken.pdf", []byte("%PDF-1.4\nthis is not a pdf"))
	require.Error(t, err)

	_, err = ParseFile(rc.SourceKindWechat, "not-xlsx.xlsx", []byte("plain text"))
	require.Error(t, err)

	_, err = ParseFile(rc.SourceKindAlipay, "empty.csv", nil)
	require.Error(t, err)
}

func TestParseCMBTransactionStatementPDFText(t *testing.T) {
	lines := []string{
		"                                                         招商银行交易流水",
		"                                        Transaction Statement of China Merchants Bank",
		"                                                     2026-01-01 -- 2026-01-31",
		"",
		"账户类型：ALL/全币种                                            开 户 行：某支行",
		"",
		"记账日期           货币         交易金额            联机余额                 交易摘要               对手信息                   客户摘要",
		"",
		"2026-01-01   CNY        200.00          200.00               朝朝宝转出              快赎投资                   朝朝宝",
		"                                                                                  待清算电子汇差-代销理财",
		"2026-01-02   CNY        -50.00          150.00               快捷支付               某商户                     消费",
		"2026-01-03   CNY        20.00           170.00",
	}
	file, err := parseCMBTransactionStatement(lines, 2)
	require.NoError(t, err)
	assert.Equal(t, "招行交易流水 PDF v1", file.Template)
	require.Len(t, file.Rows, 3)
	assert.Equal(t, "2026-01-01", file.DeclaredRangeStart)
	assert.Equal(t, "2026-01-31", file.DeclaredRangeEnd)
	assert.Equal(t, "2026-01-01", file.RangeStart)
	assert.Equal(t, "2026-01-03", file.RangeEnd)
	assert.Equal(t, int64(20000), file.Rows[0].AmountMinor)
	assert.Equal(t, int64(20000), *file.Rows[0].BalanceAfter)
	assert.Equal(t, "快赎投资", file.Rows[0].Name)
	assert.Equal(t, "朝朝宝转出 · 朝朝宝", file.Rows[0].Description)
	assert.Equal(t, int64(-5000), file.Rows[1].AmountMinor)
	assert.Equal(t, int64(15000), *file.Rows[1].BalanceAfter)
	assert.Equal(t, "某商户", file.Rows[1].Name)
	assert.Equal(t, "快捷支付 · 消费", file.Rows[1].Description)
	assert.Equal(t, int64(2000), file.Rows[2].AmountMinor)
	assert.Equal(t, int64(17000), *file.Rows[2].BalanceAfter)
	assert.Equal(t, "招商银行交易流水", file.Rows[2].Name)
	assert.Empty(t, file.Rows[2].Description)
	assert.Equal(t, int64(17000), file.TotalMinor)
	assert.Equal(t, "income", file.Rows[0].Role)
	assert.Equal(t, "expense", file.Rows[1].Role)
}

func TestDisplayPlaceholderCleaning(t *testing.T) {
	assert.Empty(t, rc.CleanDisplayValue("/"))
	assert.Empty(t, rc.CleanDisplayValue("-"))
	assert.Empty(t, rc.CleanDisplayValue(" ／ "))
	assert.Equal(t, "山姆/沃尔玛", rc.CleanDisplayValue(" 山姆/沃尔玛 "))
	assert.Equal(t, "美团 · 微信小程序", rc.JoinDisplayParts("美团", "/", "微信小程序", "美团"))

	row := &rc.ParsedRow{}
	row.SetDisplay("某商户", "某商户", "/", "商品说明")
	assert.Equal(t, "某商户", row.Name)
	assert.Equal(t, "商品说明", row.Description)
}

func TestWechatRefundDetectionAndPlaceholderCleaning(t *testing.T) {
	book := excelize.NewFile()
	sheet := book.GetSheetName(0)
	rows := [][]any{
		{"交易时间", "交易类型", "收/支", "金额(元)", "交易对方", "商品", "支付方式", "当前状态", "交易单号", "商户单号", "备注", "原交易单号"},
		{"2026-12-10 12:00:00", "微信红包（单发）", "支出", "¥10.00", "对方A", "/", "/", "已全额退款", "WX-ORIG", "MER-ORIG", "/", "/"},
		{"2026-12-11 12:00:00", "微信红包-退款", "收入", "¥10.00", "/", "/", "/", "已全额退款", "WX-REF", "/", "/", "/"},
	}
	for rowIndex, row := range rows {
		for columnIndex, value := range row {
			cell, err := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+1)
			require.NoError(t, err)
			require.NoError(t, book.SetCellValue(sheet, cell, value))
		}
	}
	buffer, err := book.WriteToBuffer()
	require.NoError(t, err)
	file, err := ParseFile(rc.SourceKindWechat, "微信支付_退款测试.xlsx", buffer.Bytes())
	require.NoError(t, err)
	require.Len(t, file.Rows, 2)

	original := file.Rows[0]
	assert.False(t, original.IsRefund)
	assert.Equal(t, "微信红包（单发）", original.Type)
	assert.Equal(t, "已全额退款", original.Status)
	assert.Equal(t, "对方A", original.Name)
	assert.Empty(t, original.Description)
	assert.Empty(t, original.PaymentParts)
	assert.False(t, original.PaymentPartsInvalid)

	refund := file.Rows[1]
	assert.True(t, refund.IsRefund)
	assert.Equal(t, "微信红包-退款", refund.Type)
	assert.Empty(t, refund.Name)
	assert.Empty(t, refund.Description)
	assert.Empty(t, refund.PaymentParts)
	assert.False(t, refund.PaymentPartsInvalid)
}

func TestParsePaymentPartsPlaceholdersDiscountsAndCombinations(t *testing.T) {
	for _, value := range []string{"", " ", "/", "／", "-", "—"} {
		parts, invalid := parsePaymentParts(value)
		assert.Empty(t, parts, "placeholder %q should not produce funding parts", value)
		assert.False(t, invalid, "placeholder %q should not be invalid", value)
	}

	parts, invalid := parsePaymentParts("花呗&碰一下立减")
	require.False(t, invalid)
	require.Len(t, parts, 1)
	assert.Equal(t, "花呗", parts[0].AccountHint)
	assert.False(t, parts[0].AmountDeclared)

	parts, invalid = parsePaymentParts("花呗分期(3期)&政府补贴")
	require.False(t, invalid)
	require.Len(t, parts, 1)
	assert.Equal(t, "花呗分期(3期)", parts[0].AccountHint)

	parts, invalid = parsePaymentParts("花呗&支付宝随机立减")
	require.False(t, invalid)
	require.Len(t, parts, 1)
	assert.Equal(t, "花呗", parts[0].AccountHint)

	parts, invalid = parsePaymentParts("花呗&优惠")
	require.False(t, invalid)
	require.Len(t, parts, 1)
	assert.Equal(t, "花呗", parts[0].AccountHint)

	parts, invalid = parsePaymentParts("招商银行储蓄卡(9566)&余额宝")
	require.False(t, invalid)
	require.Len(t, parts, 2)
	assert.Equal(t, "招商银行储蓄卡(9566)", parts[0].AccountHint)
	assert.Equal(t, "余额宝", parts[1].AccountHint)
	assert.False(t, parts[0].AmountDeclared)
	assert.False(t, parts[1].AmountDeclared)
}

func TestParseSavingsSimplePDFTemplate(t *testing.T) {
	text := strings.Join([]string{
		"交易日期 记账日期 交易摘要 支出 存入 余额",
		"2026-12-01 2026-12-01 超市消费 -10.00 990.00",
	}, "\n")
	file, err := parseSavingsPDF(text, 1)
	require.NoError(t, err)
	require.Len(t, file.Rows, 1)
	assert.Equal(t, int64(-1000), file.Rows[0].AmountMinor)
	assert.Equal(t, "超市消费", file.Rows[0].Name)
	require.NotNil(t, file.Rows[0].BalanceAfter)
	assert.Equal(t, int64(99000), *file.Rows[0].BalanceAfter)
}

func TestParseAlipayRefundedOriginalRemainsExpense(t *testing.T) {
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,原交易订单号\n" +
		"2026-12-05 10:00:00,购物,某商店,商品A,支出,75.00,余额,已全额退款,ORIG-A,\n" +
		"2026-12-06 10:00:00,购物,某商店,商品A退款,收入,20.00,余额,退款成功,REF-A,ORIG-A\n")
	file, err := ParseFile(rc.SourceKindAlipay, "alipay.csv", csv)
	require.NoError(t, err)
	require.Len(t, file.Rows, 2)
	original := file.Rows[0]
	assert.False(t, original.IsRefund)
	assert.Equal(t, "expense", original.Role)
	assert.Equal(t, int64(-7500), original.AmountMinor)
	refund := file.Rows[1]
	assert.True(t, refund.IsRefund)
	assert.Equal(t, "income", refund.Role)
	assert.Equal(t, int64(2000), refund.AmountMinor)
}

func TestParseMalformedFundingClauseIsFlagged(t *testing.T) {
	csv := []byte("交易时间,交易分类,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号\n" +
		"2026-12-07 10:00:00,购物,某商店,商品,支出,75.00,招商银行储蓄卡:75.001,交易成功,ORD-BAD-FUNDING-1\n" +
		"2026-12-07 10:00:00,购物,某商店,商品,支出,75.00,零钱:abc,交易成功,ORD-BAD-FUNDING-2\n" +
		"2026-12-07 10:00:00,购物,某商店,商品,支出,75.00,零钱:0.00,交易成功,ORD-BAD-FUNDING-3\n" +
		"2026-12-07 10:00:00,购物,某商店,商品,支出,75.00,招商银行储蓄卡:未知,交易成功,ORD-BAD-FUNDING-4\n" +
		"2026-12-07 10:00:00,购物,某商店,商品,支出,75.00,零钱,交易成功,ORD-GOOD-FUNDING\n")
	file, err := ParseFile(rc.SourceKindAlipay, "alipay.csv", csv)
	require.NoError(t, err)
	require.Len(t, file.Rows, 5)
	for index := 0; index < 4; index++ {
		assert.True(t, file.Rows[index].PaymentPartsInvalid, "row %d should be flagged", index)
	}
	assert.False(t, file.Rows[4].PaymentPartsInvalid)
	require.Len(t, file.Rows[4].PaymentParts, 1)
	assert.False(t, file.Rows[4].PaymentParts[0].AmountDeclared)
}
