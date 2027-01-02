package reconciliation

import (
	"regexp"
	"strings"

	"github.com/mayswind/ezbookkeeping/pkg/converters/excel"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

type xlsxRow struct {
	rowId string
	items []string
}

func parseWechatXlsx(data []byte) (*rc.ParsedFile, error) {
	table, err := excel.CreateNewExcelOOXMLFileBasicDataTable(data, false)
	if err != nil {
		return nil, rc.NewParseError("XLSX 文件无法打开", err.Error())
	}
	iterator := table.DataRowIterator()
	rows := make([]xlsxRow, 0, table.DataRowCount())
	for iterator.HasNext() {
		row := iterator.Next()
		if row == nil {
			continue
		}
		items := make([]string, row.ColumnCount())
		for i := 0; i < row.ColumnCount(); i++ {
			items[i] = strings.TrimSpace(row.GetData(i))
		}
		rows = append(rows, xlsxRow{rowId: iterator.CurrentRowId(), items: items})
	}
	if len(rows) == 0 {
		return nil, rc.NewParseError("XLSX 文件没有内容", "")
	}

	headerIndex := -1
	for index, row := range rows {
		joined := strings.Join(row.items, "")
		if (strings.Contains(joined, "交易时间") || strings.Contains(joined, "交易创建时间")) &&
			(strings.Contains(joined, "金额") || strings.Contains(joined, "金额(元)")) &&
			(strings.Contains(joined, "交易单号") || strings.Contains(joined, "交易订单号") || strings.Contains(joined, "收/支") || strings.Contains(joined, "交易状态")) {
			headerIndex = index
			break
		}
	}
	if headerIndex < 0 {
		return nil, rc.NewParseError("未找到微信支付账单表头", "")
	}
	header := rows[headerIndex].items
	timeIndex := findColumnIndex(header, "交易时间", "交易创建时间", "创建时间")
	typeIndex := findColumnIndex(header, "交易类型", "类型")
	directionIndex := findColumnIndex(header, "收/支", "收支")
	amountIndex := findColumnIndex(header, "金额(元)", "金额（元）", "金额")
	counterpartyIndex := findColumnIndex(header, "交易对方", "对方")
	productIndex := findColumnIndex(header, "商品", "商品说明", "商品名称")
	paymentIndex := findColumnIndex(header, "支付方式", "收/付款方式", "资金渠道")
	fundingDetailIndex := findColumnIndex(header, "出资明细", "支付明细", "组合支付明细")
	statusIndex := findColumnIndex(header, "当前状态", "交易状态", "状态")
	orderIndex := findColumnIndex(header, "交易单号", "交易订单号", "订单号")
	merchantIndex := findColumnIndex(header, "商户单号", "商家订单号")
	remarkIndex := findColumnIndex(header, "备注")
	relatedIndex := findColumnIndex(header, "原交易单号", "原交易订单号", "原订单号", "原交易号")
	if timeIndex < 0 || amountIndex < 0 {
		return nil, rc.NewParseError("微信支付账单缺少交易时间或金额列", "")
	}

	metaLines := make([]string, 0, headerIndex)
	for i := 0; i < headerIndex; i++ {
		metaLines = append(metaLines, strings.Join(rows[i].items, " "))
	}
	rangeStart, rangeEnd := extractRangeFromLines(metaLines)
	file := &rc.ParsedFile{
		Kind:               rc.SourceKindWechat,
		Template:           "微信支付账单 XLSX",
		Pages:              1,
		DeclaredRangeStart: rangeStart,
		DeclaredRangeEnd:   rangeEnd,
		Metadata:           map[string]string{},
	}

	ordinal := 0
	for index := headerIndex + 1; index < len(rows); index++ {
		row := rows[index]
		items := row.items
		if len(items) == 0 {
			continue
		}
		joined := strings.Join(items, "")
		if strings.HasPrefix(joined, "#") || strings.TrimSpace(joined) == "" {
			continue
		}
		timeValue := rowCell(items, timeIndex)
		if !looksLikeDate(timeValue) {
			// footer or metadata
			if strings.Contains(joined, "笔记录") || strings.Contains(joined, "合计") {
				continue
			}
			continue
		}
		bookDay, timeUnix, dateOnly, ok := parseDateTime(timeValue)
		if !ok {
			return nil, rc.NewParseError("交易时间格式无法识别", "第 "+itoa(index+1)+" 行")
		}
		amount, err := rc.ParseAmountMinor(strings.TrimPrefix(rowCell(items, amountIndex), "¥"))
		if err != nil {
			return nil, rc.NewParseError("金额格式无法识别: "+err.Error(), "第 "+itoa(index+1)+" 行")
		}
		ordinal++
		parsed := &rc.ParsedRow{
			Source:            rc.SourceKindWechat,
			Ordinal:           ordinal,
			Locator:           "第 " + itoa(index+1) + " 行",
			ExternalId:        rowCell(items, orderIndex),
			Type:              strings.TrimSpace(rowCell(items, typeIndex)),
			Currency:          "CNY",
			BookDay:           bookDay,
			TimeUnix:          timeUnix,
			DateOnly:          dateOnly,
			Status:            rowCell(items, statusIndex),
			RelatedExternalId: rowCell(items, relatedIndex),
		}
		parsed.SetDisplay(rowCell(items, counterpartyIndex), rowCell(items, productIndex), rowCell(items, remarkIndex))
		// A refunded original expense can also carry a status such as "已全额退款".
		// Only treat the row as a refund transaction when its transaction type says so,
		// or when it is an incoming row whose status identifies a refund.
		direction := strings.TrimSpace(rowCell(items, directionIndex))
		if strings.Contains(rowCell(items, typeIndex), "退款") ||
			(direction == "收入" && strings.Contains(parsed.Status, "退款")) {
			if !strings.Contains(parsed.Status, "关闭") {
				parsed.IsRefund = true
			}
		}
		if parsed.ExternalId == "" {
			parsed.ExternalId = rowCell(items, merchantIndex)
		}
		if fundingDetail := rowCell(items, fundingDetailIndex); fundingDetail != "" {
			parsed.PaymentParts, parsed.PaymentPartsInvalid = parsePaymentParts(fundingDetail)
		} else if payment := rowCell(items, paymentIndex); payment != "" {
			parsed.PaymentParts, parsed.PaymentPartsInvalid = parsePaymentParts(payment)
		}
		closed := strings.Contains(parsed.Status, "关闭")
		switch {
		case closed:
			parsed.DeclaredClosed = true
			parsed.AmountMinor = 0
			parsed.Role = "zero"
		case direction == "收入":
			parsed.AmountMinor = abs64(amount)
			parsed.Role = "income"
		case direction == "支出" || direction == "":
			parsed.AmountMinor = -abs64(amount)
			parsed.Role = "expense"
		case direction == "/" || direction == "不计收支":
			parsed.AmountMinor = 0
			parsed.Role = "zero"
		default:
			if amount < 0 {
				parsed.AmountMinor = amount
				parsed.Role = "expense"
			} else {
				parsed.AmountMinor = amount
				parsed.Role = "income"
			}
		}
		file.Rows = append(file.Rows, parsed)
		file.TotalMinor += parsed.AmountMinor
	}
	validateParsedRange(file, rangeStart, rangeEnd)
	if file.RangeStart == "" || file.RangeEnd == "" {
		return nil, rc.NewParseError("无法确定流水日期范围（缺少起始/终止时间）", "")
	}
	if len(file.Rows) == 0 {
		return file, nil
	}
	return file, nil
}

var _ = regexp.MustCompile
