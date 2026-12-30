package reconciliation

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

const pdfExtractionTimeout = 30 * time.Second
const pdfMaxOutputBytes = 32 * 1024 * 1024

// extractPDFText runs the restricted pdftotext process with fixed arguments.
// The original file is written to a private temp file and never logged.
func extractPDFText(data []byte) (string, int, error) {
	binaryPath, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", 0, rc.NewParseError("PDF 解析工具 pdftotext 不可用", "")
	}
	tempFile, err := os.CreateTemp("", "ezb-recon-*.pdf")
	if err != nil {
		return "", 0, rc.NewParseError("无法创建临时文件以解析 PDF", "")
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)
	if _, err = tempFile.Write(data); err != nil {
		tempFile.Close()
		return "", 0, rc.NewParseError("无法写入临时 PDF 文件", "")
	}
	if err = tempFile.Close(); err != nil {
		return "", 0, rc.NewParseError("无法关闭临时 PDF 文件", "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), pdfExtractionTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, "-layout", "-enc", "UTF-8", tempPath, "-")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", 0, rc.NewParseError("PDF 文本提取超时", "")
		}
		return "", 0, rc.NewParseError("PDF 文本提取失败", "")
	}
	if stdout.Len() > pdfMaxOutputBytes {
		return "", 0, rc.NewParseError("PDF 文本内容过大", "")
	}
	text := stdout.String()
	if strings.TrimSpace(strings.ReplaceAll(text, "\f", "")) == "" {
		return "", 0, rc.NewParseError("PDF 中没有可提取的文本，无法可靠解析", "")
	}
	pages := strings.Count(text, "\f")
	if pages == 0 {
		pages = 1
	}
	return text, pages, nil
}

func pdfLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\f", "\n")
	raw := strings.Split(text, "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		lines = append(lines, strings.TrimRight(line, " \t"))
	}
	return lines
}

var savingsRowPattern = regexp.MustCompile(`^\s*(\d{4}[-/]\d{2}[-/]\d{2})\s+(\d{4}[-/]\d{2}[-/]\d{2})\s+(.+?)\s+(-?[0-9][0-9,]*\.\d{2})\s+(-?[0-9][0-9,]*\.\d{2})\s+(-?[0-9][0-9,]*\.\d{2})\s*$`)
var savingsSimpleRowPattern = regexp.MustCompile(`^\s*(\d{4}[-/]\d{2}[-/]\d{2})\s+(\d{4}[-/]\d{2}[-/]\d{2})\s+(.+?)\s+(-?[0-9][0-9,]*\.\d{2})\s+(-?[0-9][0-9,]*\.\d{2})\s*$`)

func parseSavingsPDF(text string, pages int) (*rc.ParsedFile, error) {
	lines := pdfLines(text)
	if isCMBTransactionStatement(lines) {
		return parseCMBTransactionStatement(lines, pages)
	}
	metadata := parseMetadataLines(lines)
	metadataFromLines(lines, metadata)
	rangeStart, rangeEnd := extractRangeFromLines(lines)
	if start := metadataDate(metadata, "起始日期", "开始日期", "账单起始日"); start != "" {
		rangeStart = start
	}
	if end := metadataDate(metadata, "截止日期", "结束日期", "账单截止日"); end != "" {
		rangeEnd = end
	}
	opening, hasOpening := metadataMinor(metadata, "期初余额", "上期余额", "期初结余", "上期结余")
	currency := firstMetadata(metadata, "币种")
	if currency == "" {
		currency = "CNY"
	}

	headerFound := false
	for _, line := range lines {
		if strings.Contains(line, "交易日期") && (strings.Contains(line, "余额") || strings.Contains(line, "支出") || strings.Contains(line, "存入")) {
			headerFound = true
			break
		}
	}
	if !headerFound {
		return nil, rc.NewParseError("未找到招行储蓄卡对账单表头", "")
	}

	file := &rc.ParsedFile{
		Kind:               rc.SourceKindSavings,
		Template:           "招行储蓄卡对账单 v1",
		Pages:              pages,
		DeclaredRangeStart: rangeStart,
		DeclaredRangeEnd:   rangeEnd,
		Metadata:           metadata,
	}

	rowOrdinal := 0
	for index, line := range lines {
		match := savingsRowPattern.FindStringSubmatch(line)
		if len(match) == 7 {
			bookDay, _, _, ok := parseDateTime(strings.ReplaceAll(match[1], "/", "-"))
			if !ok {
				return nil, rc.NewParseError("交易日格式无法识别", "第 "+itoa(index+1)+" 行")
			}
			outMinor, err := rc.ParseAmountMinor(match[4])
			if err != nil {
				return nil, rc.NewParseError("支出金额格式无法识别", "第 "+itoa(index+1)+" 行")
			}
			inMinor, err := rc.ParseAmountMinor(match[5])
			if err != nil {
				return nil, rc.NewParseError("存入金额格式无法识别", "第 "+itoa(index+1)+" 行")
			}
			balance, err := rc.ParseAmountMinor(match[6])
			if err != nil {
				return nil, rc.NewParseError("余额格式无法识别", "第 "+itoa(index+1)+" 行")
			}
			rowOrdinal++
			amount := inMinor - outMinor
			row := &rc.ParsedRow{
				Source:       rc.SourceKindSavings,
				Ordinal:      rowOrdinal,
				Locator:      "第 " + itoa(index+1) + " 行",
				AmountMinor:  amount,
				Currency:     currency,
				BookDay:      bookDay,
				TimeUnix:     rc.DateAtNoonUnix(bookDay),
				DateOnly:     true,
				BalanceAfter: &balance,
				Status:       "交易成功",
			}
			row.Type = rc.CleanDisplayValue(match[3])
			row.SetDisplay(match[3])
			assignRole(row)
			if row.AmountMinor > 0 && strings.Contains(row.FullText(), "退款") {
				row.IsRefund = true
			}
			file.Rows = append(file.Rows, row)
			file.TotalMinor += amount
			continue
		}
		simpleMatch := savingsSimpleRowPattern.FindStringSubmatch(line)
		if len(simpleMatch) == 6 {
			bookDay, _, _, ok := parseDateTime(strings.ReplaceAll(simpleMatch[1], "/", "-"))
			if !ok {
				continue
			}
			amount, err := rc.ParseAmountMinor(simpleMatch[3])
			if err != nil {
				return nil, rc.NewParseError("金额格式无法识别", "第 "+itoa(index+1)+" 行")
			}
			balance, err := rc.ParseAmountMinor(simpleMatch[5])
			if err != nil {
				return nil, rc.NewParseError("余额格式无法识别", "第 "+itoa(index+1)+" 行")
			}
			rowOrdinal++
			row := &rc.ParsedRow{
				Source:       rc.SourceKindSavings,
				Ordinal:      rowOrdinal,
				Locator:      "第 " + itoa(index+1) + " 行",
				AmountMinor:  amount,
				Currency:     currency,
				BookDay:      bookDay,
				TimeUnix:     rc.DateAtNoonUnix(bookDay),
				DateOnly:     true,
				BalanceAfter: &balance,
				Status:       "交易成功",
			}
			row.Type = rc.CleanDisplayValue(simpleMatch[2])
			row.SetDisplay(simpleMatch[2])
			assignRole(row)
			if row.AmountMinor > 0 && strings.Contains(row.FullText(), "退款") {
				row.IsRefund = true
			}
			file.Rows = append(file.Rows, row)
			file.TotalMinor += amount
		}
	}

	// Bank statements are often newest-first. Restore ascending order before balance checks.
	if len(file.Rows) > 1 && file.Rows[0].BookDay > file.Rows[len(file.Rows)-1].BookDay {
		for left, right := 0, len(file.Rows)-1; left < right; left, right = left+1, right-1 {
			file.Rows[left], file.Rows[right] = file.Rows[right], file.Rows[left]
		}
	}
	for index, row := range file.Rows {
		row.Ordinal = index + 1
	}

	if len(file.Rows) > 0 {
		var previous int64
		havePrevious := hasOpening
		if havePrevious {
			previous = opening
		}
		for _, row := range file.Rows {
			if row.BalanceAfter == nil {
				havePrevious = false
				continue
			}
			if havePrevious && previous+row.AmountMinor != *row.BalanceAfter {
				return nil, rc.NewParseError("相邻余额校验失败：与上一笔余额和本笔金额不一致", row.Locator)
			}
			previous = *row.BalanceAfter
			havePrevious = true
		}
	}

	validateParsedRange(file, rangeStart, rangeEnd)
	if err := validateMetadataTotals(file); err != nil {
		return nil, err
	}
	if file.RangeStart == "" || file.RangeEnd == "" {
		return nil, rc.NewParseError("无法确定流水日期范围（缺少起始/截止日期）", "")
	}
	return file, nil
}

var cmbTransactionStatementRangePattern = regexp.MustCompile(`(\d{4}[-/]\d{2}[-/]\d{2})\s+--\s+(\d{4}[-/]\d{2}[-/]\d{2})`)
var cmbTransactionStatementRowPattern = regexp.MustCompile(`^\s*(\d{4}[-/]\d{2}[-/]\d{2})\s+([A-Za-z]{3})\s+(-?[0-9][0-9,]*\.\d{2})\s+(-?[0-9][0-9,]*\.\d{2})(?:\s+(.*))?$`)
var cmbColumnSeparatorPattern = regexp.MustCompile(`\s{2,}`)

func isCMBTransactionStatement(lines []string) bool {
	for _, line := range lines {
		if strings.Contains(line, "招商银行交易流水") || strings.Contains(line, "Transaction Statement of China Merchants Bank") {
			return true
		}
	}
	return false
}

// parseCMBTransactionStatement parses the CMB online-banking transaction
// statement export (the "招商银行交易流水" template), which has columns
// 记账日期/货币/交易金额/联机余额/交易摘要/对手信息/客户摘要 and may span many pages.
func parseCMBTransactionStatement(lines []string, pages int) (*rc.ParsedFile, error) {
	headerFound := false
	for _, line := range lines {
		if strings.Contains(line, "记账日期") && strings.Contains(line, "交易金额") &&
			strings.Contains(line, "联机余额") && (strings.Contains(line, "交易摘要") || strings.Contains(line, "对手信息")) {
			headerFound = true
			break
		}
	}
	if !headerFound {
		return nil, rc.NewParseError("未找到招商银行交易流水表头", "")
	}

	rangeStart, rangeEnd := "", ""
	for _, line := range lines {
		if match := cmbTransactionStatementRangePattern.FindStringSubmatch(line); len(match) == 3 {
			rangeStart = strings.ReplaceAll(match[1], "/", "-")
			rangeEnd = strings.ReplaceAll(match[2], "/", "-")
			break
		}
	}

	file := &rc.ParsedFile{
		Kind:               rc.SourceKindSavings,
		Template:           "招行交易流水 PDF v1",
		Pages:              pages,
		DeclaredRangeStart: rangeStart,
		DeclaredRangeEnd:   rangeEnd,
		Metadata:           map[string]string{},
	}
	for index, line := range lines {
		match := cmbTransactionStatementRowPattern.FindStringSubmatch(line)
		if len(match) < 5 {
			continue
		}
		bookDay, _, _, ok := parseDateTime(strings.ReplaceAll(match[1], "/", "-"))
		if !ok {
			return nil, rc.NewParseError("交易日格式无法识别", "第 "+itoa(index+1)+" 行")
		}
		amount, err := rc.ParseAmountMinor(match[3])
		if err != nil {
			return nil, rc.NewParseError("交易金额格式无法识别", "第 "+itoa(index+1)+" 行")
		}
		balance, err := rc.ParseAmountMinor(match[4])
		if err != nil {
			return nil, rc.NewParseError("联机余额格式无法识别", "第 "+itoa(index+1)+" 行")
		}
		columns := make([]string, 0, 3)
		if len(match) == 6 && strings.TrimSpace(match[5]) != "" {
			for _, part := range cmbColumnSeparatorPattern.Split(strings.TrimSpace(match[5]), -1) {
				if cleaned := rc.CleanDisplayValue(part); cleaned != "" {
					columns = append(columns, cleaned)
				}
			}
		}
		summary, counterparty, customerSummary := "", "", ""
		if len(columns) > 0 {
			summary = columns[0]
		}
		if len(columns) > 1 {
			counterparty = cleanCounterpartyDisplay(columns[1])
		}
		if len(columns) > 2 {
			customerSummary = strings.Join(columns[2:], " ")
		}
		displayName := counterparty
		if displayName == "" {
			displayName = summary
		}
		currency := strings.ToUpper(strings.TrimSpace(match[2]))
		if currency == "" {
			currency = "CNY"
		}
		ordinal := len(file.Rows) + 1
		row := &rc.ParsedRow{
			Source:       rc.SourceKindSavings,
			Ordinal:      ordinal,
			Locator:      "第 " + itoa(index+1) + " 行",
			AmountMinor:  amount,
			Currency:     currency,
			BookDay:      bookDay,
			TimeUnix:     rc.DateAtNoonUnix(bookDay),
			DateOnly:     true,
			BalanceAfter: &balance,
			Status:       "交易成功",
		}
		row.Type = summary
		details := make([]string, 0, 2)
		if summary != displayName {
			details = append(details, summary)
		}
		if customerSummary != "" && customerSummary != displayName {
			details = append(details, customerSummary)
		}
		row.SetDisplay(displayName, details...)
		if row.Name == "" {
			row.Name = "招商银行交易流水"
		}
		assignRole(row)
		if row.AmountMinor > 0 && strings.Contains(row.FullText(), "退款") {
			row.IsRefund = true
		}
		file.Rows = append(file.Rows, row)
		file.TotalMinor += amount
	}

	if len(file.Rows) > 1 && file.Rows[0].BookDay > file.Rows[len(file.Rows)-1].BookDay {
		for left, right := 0, len(file.Rows)-1; left < right; left, right = left+1, right-1 {
			file.Rows[left], file.Rows[right] = file.Rows[right], file.Rows[left]
		}
	}
	for index, row := range file.Rows {
		row.Ordinal = index + 1
	}

	var previous int64
	for index, row := range file.Rows {
		if row.BalanceAfter == nil {
			continue
		}
		if index > 0 && previous+row.AmountMinor != *row.BalanceAfter {
			return nil, rc.NewParseError("相邻余额校验失败：与上一笔余额和本笔金额不一致", row.Locator)
		}
		previous = *row.BalanceAfter
	}

	validateParsedRange(file, rangeStart, rangeEnd)
	if file.RangeStart == "" || file.RangeEnd == "" {
		return nil, rc.NewParseError("无法确定流水日期范围（缺少起始/截止日期）", "")
	}
	return file, nil
}

func cleanCounterpartyDisplay(value string) string {
	value = rc.CleanDisplayValue(value)
	fields := strings.Fields(value)
	if len(fields) > 1 {
		last := fields[len(fields)-1]
		allDigits := len(last) >= 4
		for _, r := range last {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return strings.Join(fields[:len(fields)-1], " ")
		}
	}
	return value
}

var cardRowPattern = regexp.MustCompile(`^\s*(\d{4}[-/]\d{2}[-/]\d{2})\s+(\d{4}[-/]\d{2}[-/]\d{2})\s+(.+?)\s+(-?[0-9][0-9,]*\.\d{2})(?:\s+([0-9*]+))?\s*$`)

func parseCardPDF(text string, pages int) (*rc.ParsedFile, error) {
	lines := pdfLines(text)
	metadata := parseMetadataLines(lines)
	rangeStart, rangeEnd := extractRangeFromLines(lines)
	if start := metadataDate(metadata, "起始日期", "账单起始日", "账单周期开始"); start != "" {
		rangeStart = start
	}
	if end := metadataDate(metadata, "截止日期", "账单截止日", "账单周期结束"); end != "" {
		rangeEnd = end
	}
	previousBalance, hasPreviousBalance := metadataMinor(metadata, "上期结余", "上期余额", "期初余额")
	closingBalance, hasClosingBalance := metadataMinor(metadata, "本期结余", "本期余额", "期末余额")
	currency := firstMetadata(metadata, "币种")
	if currency == "" {
		currency = "CNY"
	}

	headerFound := false
	for _, line := range lines {
		if strings.Contains(line, "交易日") && (strings.Contains(line, "交易摘要") || strings.Contains(line, "记账日")) {
			headerFound = true
			break
		}
	}
	if !headerFound {
		return nil, rc.NewParseError("未找到招行信用卡对账单表头", "")
	}

	file := &rc.ParsedFile{
		Kind:               rc.SourceKindCard,
		Template:           "招行信用卡对账单 v1",
		Pages:              pages,
		DeclaredRangeStart: rangeStart,
		DeclaredRangeEnd:   rangeEnd,
		Metadata:           metadata,
	}
	ordinal := 0
	for index, line := range lines {
		match := cardRowPattern.FindStringSubmatch(line)
		if len(match) < 5 {
			continue
		}
		bookDay, _, _, ok := parseDateTime(strings.ReplaceAll(match[1], "/", "-"))
		if !ok {
			return nil, rc.NewParseError("交易日格式无法识别", "第 "+itoa(index+1)+" 行")
		}
		amount, err := rc.ParseAmountMinor(match[4])
		if err != nil {
			return nil, rc.NewParseError("金额格式无法识别", "第 "+itoa(index+1)+" 行")
		}
		ordinal++
		row := &rc.ParsedRow{
			Source:      rc.SourceKindCard,
			Ordinal:     ordinal,
			Locator:     "第 " + itoa(index+1) + " 行",
			AmountMinor: amount,
			Currency:    currency,
			BookDay:     bookDay,
			TimeUnix:    rc.DateAtNoonUnix(bookDay),
			DateOnly:    true,
			Status:      "交易成功",
		}
		row.Type = rc.CleanDisplayValue(match[3])
		row.SetDisplay(match[3])
		assignRole(row)
		if row.AmountMinor > 0 && strings.Contains(row.FullText(), "退款") {
			row.IsRefund = true
		}
		file.Rows = append(file.Rows, row)
		file.TotalMinor += amount
	}

	if hasPreviousBalance && hasClosingBalance {
		if previousBalance+file.TotalMinor != closingBalance {
			return nil, rc.NewParseError("账单余额校验失败：上期结余加本期交易不等于本期结余", "")
		}
	}

	validateParsedRange(file, rangeStart, rangeEnd)
	if file.RangeStart == "" || file.RangeEnd == "" {
		return nil, rc.NewParseError("无法确定账单周期", "")
	}
	return file, nil
}

func assignRole(row *rc.ParsedRow) {
	if row.AmountMinor < 0 {
		row.Role = "expense"
	} else if row.AmountMinor > 0 {
		row.Role = "income"
	} else {
		row.Role = "zero"
	}
}
