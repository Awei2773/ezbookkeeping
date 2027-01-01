package reconciliation

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	csvconv "github.com/mayswind/ezbookkeeping/pkg/converters/csv"
	"github.com/mayswind/ezbookkeeping/pkg/converters/datatable"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func readCsvLines(data []byte) ([]*datatable.PlainTextDataTableLineData, error) {
	if utf8.Valid(data) {
		return csvconv.CreateNewCsvReader(bytes.NewReader(data), ',', true).ReadAllLines(core.NewNullContext())
	}
	return csvconv.CreateNewCsvReaderFromData(data, simplifiedchinese.GB18030.NewDecoder(), ',', true).ReadAllLines(core.NewNullContext())
}

func lineText(items []string) string {
	return strings.TrimSpace(strings.Join(items, " "))
}

func isIgnorableLine(items []string) bool {
	if len(items) == 0 {
		return true
	}
	first := strings.TrimSpace(items[0])
	if first == "" {
		return true
	}
	if strings.HasPrefix(first, "#") || strings.HasPrefix(first, "-") {
		return true
	}
	return false
}

func extractRangeFromLines(lines []string) (string, string) {
	startPattern := regexp.MustCompile(`(?:起始时间|起始日期|开始日期|开始时间|账单起始日|账单开始日期)\s*[:：]?\s*\[?(\d{4}[-/]\d{2}[-/]\d{2})`)
	endPattern := regexp.MustCompile(`(?:终止时间|截止日期|结束日期|结束时间|账单截止日|账单结束日期)\s*[:：]?\s*\[?(\d{4}[-/]\d{2}[-/]\d{2})`)
	var start, end string
	for _, line := range lines {
		if start == "" {
			if match := startPattern.FindStringSubmatch(line); len(match) == 2 {
				start = strings.ReplaceAll(match[1], "/", "-")
			}
		}
		if end == "" {
			if match := endPattern.FindStringSubmatch(line); len(match) == 2 {
				end = strings.ReplaceAll(match[1], "/", "-")
			}
		}
	}
	return start, end
}

func metadataFromLines(lines []string, metadata map[string]string) {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		for _, pair := range []struct {
			keys []string
			key  string
		}{
			{[]string{"期初余额", "上期余额", "期初结余", "上期结余"}, "期初余额"},
			{[]string{"交易笔数", "笔数"}, "交易笔数"},
			{[]string{"支出合计", "支出总额"}, "支出合计"},
			{[]string{"收入合计", "收入总额"}, "收入合计"},
			{[]string{"合计", "交易金额合计"}, "合计"},
			{[]string{"币种"}, "币种"},
		} {
			for _, candidate := range pair.keys {
				pattern := regexp.MustCompile(candidate + `\s*[:：]?\s*\[?(-?[0-9][0-9,]*\.\d{2}|[0-9]+笔|\d+|[A-Z]{3})`)
				if match := pattern.FindStringSubmatch(line); len(match) == 2 {
					if _, exists := metadata[pair.key]; !exists {
						metadata[pair.key] = match[1]
					}
				}
			}
		}
	}
}

func findHeaderLine(lines []*datatable.PlainTextDataTableLineData, predicate func([]string) bool) int {
	for index, line := range lines {
		if line == nil || isIgnorableLine(line.Items) {
			continue
		}
		if predicate(line.Items) {
			return index
		}
	}
	return -1
}

func parsePaymentParts(value string) ([]*rc.PaymentPart, bool) {
	value = rc.CleanDisplayValue(value)
	if value == "" {
		return nil, false
	}
	pieces := regexp.MustCompile(`[;；\n&＆]`).Split(value, -1)
	parts := make([]*rc.PaymentPart, 0, len(pieces))
	partPattern := regexp.MustCompile(`^\s*(.*?)\s*[:：]\s*(-?[0-9][0-9,]*\.?\d*)\s*$`)
	invalid := false
	for _, piece := range pieces {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		if match := partPattern.FindStringSubmatch(piece); len(match) == 3 {
			minor, err := rc.ParseAmountMinor(match[2])
			if err == nil && minor > 0 {
				parts = append(parts, &rc.PaymentPart{AccountHint: strings.TrimSpace(match[1]), AmountMinor: minor, AmountDeclared: true})
			} else {
				// Keep a malformed funding clause visible instead of dropping it
				// and letting the row fall back to the platform wallet.
				invalid = true
			}
			continue
		}
		if strings.ContainsAny(piece, ":：") {
			// A funding clause that declares an amount separator but does not
			// parse as a valid amount must not be treated as a pure account hint.
			invalid = true
			continue
		}
		// Discounts can be exported alongside the actual funding method, for
		// example "花呗&碰一下立减". They do not represent funding accounts and
		// must not make a single funding source look like a combination payment.
		if isPaymentDiscount(piece) {
			continue
		}
		parts = append(parts, &rc.PaymentPart{AccountHint: piece})
	}
	if len(parts) == 0 {
		return nil, invalid || strings.TrimSpace(value) != ""
	}
	return parts, invalid
}

func isPaymentDiscount(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, marker := range []string{"立减", "红包", "补贴", "优惠", "折扣", "抵扣", "满减"} {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

func parseCsvByKind(kind string, data []byte) (*rc.ParsedFile, error) {
	lines, err := readCsvLines(data)
	if err != nil {
		return nil, rc.NewParseError("CSV 文件格式无法解析", err.Error())
	}
	if len(lines) == 0 {
		return nil, rc.NewParseError("CSV 文件没有内容", "")
	}

	sourceText := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != nil {
			sourceText = append(sourceText, lineText(line.Items))
		}
	}

	alipayHeaderIndex := findHeaderLine(lines, func(items []string) bool {
		joined := strings.Join(items, "")
		return (strings.Contains(joined, "交易时间") || strings.Contains(joined, "交易创建时间") || strings.Contains(joined, "付款时间")) &&
			strings.Contains(joined, "金额") && (strings.Contains(joined, "收/支") || strings.Contains(joined, "交易状态"))
	})
	if alipayHeaderIndex >= 0 || kind == rc.SourceKindAlipay {
		if alipayHeaderIndex >= 0 {
			return parseAlipayCsv(kind, lines, alipayHeaderIndex, sourceText)
		}
		// A minimal synthetic Alipay CSV (date,description,amount) is still supported.
	}

	headerIndex := findHeaderLine(lines, func(items []string) bool {
		joined := strings.ToLower(strings.Join(items, ""))
		hasDate := strings.Contains(joined, "date") || strings.Contains(joined, "日期")
		hasAmount := strings.Contains(joined, "amount") || strings.Contains(joined, "金额")
		return hasDate && hasAmount
	})
	if headerIndex < 0 {
		return nil, rc.NewParseError("无法识别 CSV 表头", "")
	}
	return parseSimpleCsv(kind, lines, headerIndex, sourceText)
}

func parseSimpleCsv(kind string, lines []*datatable.PlainTextDataTableLineData, headerIndex int, sourceText []string) (*rc.ParsedFile, error) {
	header := lines[headerIndex].Items
	dateIndex := findColumnIndex(header, "date", "日期", "交易日期", "交易时间")
	descriptionIndex := findColumnIndex(header, "merchant", "description", "摘要", "交易摘要", "交易对方", "商品说明", "商品")
	amountIndex := findColumnIndex(header, "amount", "金额", "交易金额")
	balanceIndex := findColumnIndex(header, "balance", "余额")
	externalIndex := findColumnIndex(header, "交易单号", "交易订单号", "订单号", "transaction_id", "external_id")
	statusIndex := findColumnIndex(header, "status", "状态", "交易状态")
	relatedIndex := findColumnIndex(header, "原交易订单号", "原交易单号", "原订单号", "原交易号")
	paymentIndex := findColumnIndex(header, "收/付款方式", "付款方式", "支付方式", "资金渠道", "payment")
	if dateIndex < 0 || amountIndex < 0 {
		return nil, rc.NewParseError("CSV 缺少日期或金额列", "")
	}

	metadata := make(map[string]string)
	metadataFromLines(sourceText[:headerIndex], metadata)
	rangeStart, rangeEnd := extractRangeFromLines(sourceText[:headerIndex])
	currency := strings.TrimSpace(metadata["币种"])
	if currency == "" {
		currency = "CNY"
	}

	file := &rc.ParsedFile{
		Kind:               kind,
		Template:           templateName(kind, "CSV"),
		Pages:              1,
		DeclaredRangeStart: rangeStart,
		DeclaredRangeEnd:   rangeEnd,
		Metadata:           metadata,
	}
	ordinal := 0
	for index := headerIndex + 1; index < len(lines); index++ {
		line := lines[index]
		if line == nil {
			continue
		}
		items := line.Items
		if isIgnorableLine(items) {
			continue
		}
		first := strings.TrimSpace(items[0])
		if !looksLikeDate(first) {
			// footer totals / notes are preserved as metadata, not rows
			metadataFromLines([]string{lineText(items)}, metadata)
			continue
		}
		bookDay, timeUnix, dateOnly, ok := parseDateTime(first)
		if !ok {
			return nil, rc.NewParseError("日期格式无法识别", "第 "+itoa(line.LineNumber)+" 行")
		}
		amount, err := rc.ParseAmountMinor(rowCell(items, amountIndex))
		if err != nil {
			return nil, rc.NewParseError("金额格式无法识别: "+err.Error(), "第 "+itoa(line.LineNumber)+" 行")
		}
		ordinal++
		row := &rc.ParsedRow{
			Source:            kind,
			Ordinal:           ordinal,
			Locator:           "第 " + itoa(line.LineNumber) + " 行",
			ExternalId:        rowCell(items, externalIndex),
			AmountMinor:       amount,
			Currency:          currency,
			BookDay:           bookDay,
			TimeUnix:          timeUnix,
			DateOnly:          dateOnly,
			Status:            rowCell(items, statusIndex),
			RelatedExternalId: rowCell(items, relatedIndex),
		}
		row.SetDisplay(rowCell(items, descriptionIndex))
		if paymentIndex >= 0 {
			row.PaymentParts, row.PaymentPartsInvalid = parsePaymentParts(rowCell(items, paymentIndex))
		}
		if status := row.Status; strings.Contains(status, "关闭") || strings.Contains(status, "失败") {
			row.DeclaredClosed = true
		}
		if !row.DeclaredClosed && row.AmountMinor > 0 &&
			(strings.Contains(row.Status, "退款") || strings.Contains(row.FullText(), "退款")) {
			row.IsRefund = true
		}
		if row.AmountMinor > 0 && !row.DeclaredClosed {
			row.Role = "income"
		} else if row.AmountMinor < 0 {
			row.Role = "expense"
		} else {
			row.Role = "zero"
		}
		if balanceIndex >= 0 {
			if balanceRaw := rowCell(items, balanceIndex); balanceRaw != "" {
				if balance, err := rc.ParseAmountMinor(balanceRaw); err == nil {
					row.BalanceAfter = &balance
				}
			}
		}
		file.Rows = append(file.Rows, row)
		file.TotalMinor += row.AmountMinor
	}

	validateParsedRange(file, rangeStart, rangeEnd)
	if err := validateMetadataTotals(file); err != nil {
		return nil, err
	}
	if file.RangeStart == "" || file.RangeEnd == "" {
		return nil, rc.NewParseError("无法确定流水日期范围", "")
	}
	return file, nil
}

func parseAlipayCsv(kind string, lines []*datatable.PlainTextDataTableLineData, headerIndex int, sourceText []string) (*rc.ParsedFile, error) {
	header := lines[headerIndex].Items
	timeIndex := findColumnIndex(header, "交易时间", "交易创建时间", "付款时间", "创建时间")
	amountIndex := findColumnIndex(header, "金额", "金额（元）", "金额(元)", "交易金额")
	directionIndex := findColumnIndex(header, "收/支", "收支")
	statusIndex := findColumnIndex(header, "交易状态", "状态")
	counterpartyIndex := findColumnIndex(header, "交易对方", "对方")
	productIndex := findColumnIndex(header, "商品说明", "商品名称", "商品")
	orderIndex := findColumnIndex(header, "交易订单号", "交易号", "订单号")
	merchantIndex := findColumnIndex(header, "商家订单号")
	remarkIndex := findColumnIndex(header, "备注")
	fundingIndex := findColumnIndex(header, "收/付款方式", "付款方式", "支付方式", "资金渠道")
	relatedIndex := findColumnIndex(header, "原交易订单号", "原交易单号", "原订单号", "原交易号")
	if timeIndex < 0 || amountIndex < 0 {
		return nil, rc.NewParseError("支付宝 CSV 缺少交易时间或金额列", "")
	}

	metadata := make(map[string]string)
	metadataFromLines(sourceText[:headerIndex], metadata)
	rangeStart, rangeEnd := extractRangeFromLines(sourceText[:headerIndex])

	file := &rc.ParsedFile{
		Kind:               kind,
		Template:           "支付宝账单 CSV",
		Pages:              1,
		DeclaredRangeStart: rangeStart,
		DeclaredRangeEnd:   rangeEnd,
		Metadata:           metadata,
	}
	ordinal := 0
	for index := headerIndex + 1; index < len(lines); index++ {
		line := lines[index]
		if line == nil {
			continue
		}
		items := line.Items
		if isIgnorableLine(items) {
			continue
		}
		timeValue := rowCell(items, timeIndex)
		if !looksLikeDate(timeValue) {
			metadataFromLines([]string{lineText(items)}, metadata)
			continue
		}
		bookDay, timeUnix, dateOnly, ok := parseDateTime(timeValue)
		if !ok {
			return nil, rc.NewParseError("交易时间格式无法识别", "第 "+itoa(line.LineNumber)+" 行")
		}
		amount, err := rc.ParseAmountMinor(rowCell(items, amountIndex))
		if err != nil {
			return nil, rc.NewParseError("金额格式无法识别: "+err.Error(), "第 "+itoa(line.LineNumber)+" 行")
		}
		ordinal++
		row := &rc.ParsedRow{
			Source:            kind,
			Ordinal:           ordinal,
			Locator:           "第 " + itoa(line.LineNumber) + " 行",
			ExternalId:        rowCell(items, orderIndex),
			Currency:          "CNY",
			BookDay:           bookDay,
			TimeUnix:          timeUnix,
			DateOnly:          dateOnly,
			Status:            rowCell(items, statusIndex),
			RelatedExternalId: rowCell(items, relatedIndex),
		}
		currency := firstMetadata(metadata, "币种")
		if currency != "" {
			row.Currency = currency
		}
		row.SetDisplay(rowCell(items, counterpartyIndex), rowCell(items, productIndex), rowCell(items, remarkIndex))
		if merchantId := rowCell(items, merchantIndex); merchantId != "" && row.ExternalId == "" {
			row.ExternalId = merchantId
		}
		parts, partsInvalid := parsePaymentParts(rowCell(items, fundingIndex))
		row.PaymentParts = parts
		row.PaymentPartsInvalid = partsInvalid
		direction := strings.TrimSpace(rowCell(items, directionIndex))
		closed := strings.Contains(row.Status, "关闭")
		switch {
		case closed:
			row.DeclaredClosed = true
			row.AmountMinor = 0
			row.Role = "zero"
		case direction == "收入":
			row.AmountMinor = abs64(amount)
			row.Role = "income"
			// Only an incoming row can be the refund action. An original
			// spending row may still carry "已全额退款" as its terminal state;
			// the original must remain an expense and the separate refund row
			// is the income/negative-expense event.
			if strings.Contains(row.Status, "退款") || strings.Contains(row.Status, "退税") {
				row.IsRefund = true
			}
		case direction == "支出":
			row.AmountMinor = -abs64(amount)
			row.Role = "expense"
		case direction == "不计收支" || direction == "/" || direction == "":
			row.AmountMinor = 0
			row.Role = "zero"
		default:
			if amount < 0 {
				row.AmountMinor = amount
				row.Role = "expense"
			} else {
				row.AmountMinor = amount
				row.Role = "income"
			}
		}
		file.Rows = append(file.Rows, row)
		file.TotalMinor += row.AmountMinor
	}

	validateParsedRange(file, rangeStart, rangeEnd)
	if err := validateMetadataTotals(file); err != nil {
		return nil, err
	}
	if file.RangeStart == "" || file.RangeEnd == "" {
		return nil, rc.NewParseError("无法确定流水日期范围（缺少起始/终止时间）", "")
	}
	return file, nil
}

func looksLikeDate(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) < 8 {
		return false
	}
	prefix := value
	if len(prefix) > 10 {
		prefix = prefix[:10]
	}
	prefix = strings.ReplaceAll(prefix, "/", "-")
	if _, _, _, ok := parseDateTime(value); ok {
		return true
	}
	return false
}

func abs64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

func templateName(kind string, format string) string {
	switch kind {
	case rc.SourceKindSavings:
		return "招行储蓄卡对账单 " + format
	case rc.SourceKindCard:
		return "招行信用卡对账单 " + format
	case rc.SourceKindWechat:
		return "微信支付账单 " + format
	case rc.SourceKindAlipay:
		return "支付宝账单 " + format
	default:
		return format
	}
}

func validateMetadataTotals(file *rc.ParsedFile) error {
	if count, ok := metadataInt(file.Metadata, "交易笔数", "笔数"); ok {
		if count != len(file.Rows) {
			return rc.NewParseError("文件声明笔数与解析笔数不一致（声明 "+itoa(count)+"，解析 "+itoa(len(file.Rows))+"）", "")
		}
	}
	var expense, income int64
	for _, row := range file.Rows {
		if row.AmountMinor < 0 {
			expense += -row.AmountMinor
		} else if row.AmountMinor > 0 {
			income += row.AmountMinor
		}
	}
	if expected, ok := metadataMinor(file.Metadata, "支出合计", "支出总额"); ok && expected != expense {
		return rc.NewParseError("文件声明支出合计与解析结果不一致", "")
	}
	if expected, ok := metadataMinor(file.Metadata, "收入合计", "收入总额"); ok && expected != income {
		return rc.NewParseError("文件声明收入合计与解析结果不一致", "")
	}
	return nil
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits [20]byte
	position := len(digits)
	for value > 0 {
		position--
		digits[position] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		position--
		digits[position] = '-'
	}
	return string(digits[position:])
}
