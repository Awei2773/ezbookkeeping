// Package reconciliation implements adapters that turn uploaded bank/wallet files
// into normalized reconciliation rows. It reuses pkg/converters' CSV/Excel readers
// and uses the restricted pdftotext process for bank PDF statements.
package reconciliation

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

var dateTimeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006/01/02 15:04:05",
	"2006-01-02 15:04",
	"2006/01/02 15:04",
	"2006-01-02",
	"2006/01/02",
	"2006年01月02日 15:04:05",
	"2006年01月02日",
}

var cst = time.FixedZone("CST", 8*3600)

func parseDateTime(value string) (string, int64, bool, bool) {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "\"'")
	// strip common trailing timezone markers
	for _, layout := range dateTimeLayouts {
		if parsed, err := time.ParseInLocation(layout, value, cst); err == nil {
			day := parsed.Format("2006-01-02")
			if layout == "2006-01-02" || layout == "2006/01/02" || layout == "2006年01月02日" {
				return day, rc.DateAtNoonUnix(day), true, true
			}
			return day, parsed.Unix(), false, true
		}
	}
	// Alipay sometimes exports "2026-12-20 12:34:56.000"
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05.000", value, cst); err == nil {
		return parsed.Format("2006-01-02"), parsed.Unix(), false, true
	}
	return "", 0, false, false
}

func parseDateOnly(value string) (string, bool) {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "[]")
	if rc.IsValidDate(value) {
		return value, true
	}
	day, _, _, ok := parseDateTime(value)
	return day, ok
}

func stripBOM(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	return data
}

func normalizeColumnName(value string) string {
	value = strings.ReplaceAll(value, "\n", "")
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, " ", "")
	return value
}

func findColumnIndex(headers []string, candidates ...string) int {
	for _, candidate := range candidates {
		for index, header := range headers {
			if normalizeColumnName(header) == candidate {
				return index
			}
		}
	}
	for _, candidate := range candidates {
		for index, header := range headers {
			if strings.Contains(normalizeColumnName(header), candidate) {
				return index
			}
		}
	}
	return -1
}

func rowCell(items []string, index int) string {
	if index < 0 || index >= len(items) {
		return ""
	}
	return strings.TrimSpace(items[index])
}

// ParseFile dispatches a file to its real source parser. kind is the source selected
// by the operator (or inferred from the file name); content still has to match it.
func ParseFile(kind string, name string, data []byte) (*rc.ParsedFile, error) {
	data = stripBOM(data)
	if len(data) == 0 {
		return nil, rc.NewParseError("上传文件为空", "")
	}
	if kind == "" {
		kind = rc.InferSourceKind(name)
	}
	if !rc.IsValidSourceKind(kind) {
		return nil, rc.NewParseError("无法识别的来源类型", "")
	}

	if bytes.HasPrefix(data, []byte("%PDF-")) {
		if kind != rc.SourceKindSavings && kind != rc.SourceKindCard {
			return nil, rc.NewParseError("PDF 文件与所选来源类型不符", "")
		}
		text, pages, err := extractPDFText(data)
		if err != nil {
			return nil, err
		}
		if kind == rc.SourceKindSavings {
			return parseSavingsPDF(text, pages)
		}
		return parseCardPDF(text, pages)
	}

	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		if kind != rc.SourceKindWechat {
			return nil, rc.NewParseError("XLSX 文件与所选来源类型不符", "")
		}
		return parseWechatXlsx(data)
	}

	return parseCsvByKind(kind, data)
}

func validateParsedRange(file *rc.ParsedFile, fallbackStart string, fallbackEnd string) {
	// The parsed flow range is the min/max of actual rows. Declared range is the
	// statement's self-declared coverage and must never be confused with evidence.
	if file.DeclaredRangeStart == "" {
		file.DeclaredRangeStart = fallbackStart
	}
	if file.DeclaredRangeEnd == "" {
		file.DeclaredRangeEnd = fallbackEnd
	}
	minDay, maxDay := "", ""
	for _, row := range file.Rows {
		if !rc.IsValidDate(row.BookDay) {
			continue
		}
		if minDay == "" || row.BookDay < minDay {
			minDay = row.BookDay
		}
		if maxDay == "" || row.BookDay > maxDay {
			maxDay = row.BookDay
		}
	}
	if minDay == "" {
		// An explicit zero-row statement still has declared date evidence.
		minDay, maxDay = file.DeclaredRangeStart, file.DeclaredRangeEnd
	}
	file.RangeStart = minDay
	file.RangeEnd = maxDay
}

var metadataPattern = regexp.MustCompile(`^\s*([^:：]{1,16})\s*[:：]\s*(.+?)\s*$`)

func parseMetadataLines(lines []string) map[string]string {
	result := make(map[string]string)
	for _, line := range lines {
		match := metadataPattern.FindStringSubmatch(strings.TrimSpace(line))
		if len(match) == 3 {
			key := strings.TrimSpace(strings.ReplaceAll(match[1], " ", ""))
			result[key] = strings.TrimSpace(match[2])
		}
	}
	return result
}

func firstMetadata(metadata map[string]string, keys ...string) string {
	for _, key := range keys {
		if value, exists := metadata[key]; exists && value != "" {
			return value
		}
	}
	return ""
}

func metadataDate(metadata map[string]string, keys ...string) string {
	value := firstMetadata(metadata, keys...)
	if value == "" {
		return ""
	}
	// values may be "[2026-12-01 00:00:00]" or "2026-12-01 至 2026-12-31"
	value = strings.TrimSpace(strings.Trim(value, "[]"))
	for _, sep := range []string{"至", "~", " 到 ", " - "} {
		if index := strings.Index(value, sep); index > 0 {
			value = value[:index]
		}
	}
	if day, ok := parseDateOnly(value); ok {
		return day
	}
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, cst); err == nil {
		return parsed.Format("2006-01-02")
	}
	// fallback: find first date-shaped token
	if match := regexp.MustCompile(`\d{4}[-/]\d{2}[-/]\d{2}`).FindString(value); match != "" {
		return strings.ReplaceAll(match, "/", "-")
	}
	return ""
}

func metadataDateRange(metadata map[string]string, keys ...string) (string, string) {
	value := firstMetadata(metadata, keys...)
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ""
	}
	matches := regexp.MustCompile(`\d{4}[-/]\d{2}[-/]\d{2}`).FindAllString(value, 2)
	if len(matches) >= 2 {
		return strings.ReplaceAll(matches[0], "/", "-"), strings.ReplaceAll(matches[1], "/", "-")
	}
	if len(matches) == 1 {
		day := strings.ReplaceAll(matches[0], "/", "-")
		return day, ""
	}
	return "", ""
}

func metadataInt(metadata map[string]string, keys ...string) (int, bool) {
	value := firstMetadata(metadata, keys...)
	if value == "" {
		return 0, false
	}
	value = strings.NewReplacer("笔", "", " ", "", ",", "").Replace(value)
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	parsed := 0
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, false
		}
		parsed = parsed*10 + int(r-'0')
	}
	return parsed, true
}

func metadataMinor(metadata map[string]string, keys ...string) (int64, bool) {
	value := firstMetadata(metadata, keys...)
	if value == "" {
		return 0, false
	}
	// take the first amount-looking token
	match := regexp.MustCompile(`-?[0-9][0-9,]*\.\d{2}`).FindString(value)
	if match == "" {
		return 0, false
	}
	minor, err := rc.ParseAmountMinor(match)
	if err != nil {
		return 0, false
	}
	return minor, true
}

func ensureUTF8Text(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	return string(data)
}

func errorf(format string, args ...any) *rc.ParseError {
	return rc.NewParseError(fmt.Sprintf(format, args...), "")
}
