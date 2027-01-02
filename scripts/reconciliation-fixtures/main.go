// Command reconciliation-fixtures regenerates the synthetic reconciliation fixtures
// used by Go tests and the mock/demo. All data is public synthetic sample data.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	dir := filepath.Join(root, "testdata", "reconciliation", "fixtures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	if err := writeWechatXlsx(filepath.Join(dir, "微信支付_2026-12.xlsx")); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "支付宝_2026-12.csv"), []byte(alipayCsv), 0o644); err != nil {
		panic(err)
	}
	fmt.Println("reconciliation fixtures written to", dir)
}

func writeWechatXlsx(path string) error {
	file := excelize.NewFile()
	defer file.Close()
	sheet := file.GetSheetName(0)
	rows := [][]any{
		{"微信支付账单明细"},
		{"微信昵称：[合成样例]"},
		{"起始时间：[2026-12-01 00:00:00] 终止时间：[2026-12-31 23:59:59]"},
		{"交易时间", "交易类型", "交易对方", "商品", "收/支", "金额(元)", "支付方式", "当前状态", "交易单号", "商户单号", "备注"},
		{"2026-12-15 12:30:00", "商户消费", "巷口面馆", "工作午餐", "支出", "¥22.00", "零钱", "支付成功", "WX4200001", "M001", ""},
		{"2026-12-12 09:00:00", "商户消费", "关闭订单", "未支付订单", "支出", "¥99.00", "零钱", "交易关闭", "WX4200002", "M002", ""},
		{"2026-12-20 18:00:00", "商户消费", "社区超市", "日用品", "支出", "¥35.00", "招商银行储蓄卡(1234)", "支付成功", "WX4200003", "M003", ""},
		{"共3笔记录"},
	}
	for index, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, index+1)
		if err != nil {
			return err
		}
		if err = file.SetSheetRow(sheet, cell, &row); err != nil {
			return err
		}
	}
	return file.SaveAs(path)
}

const alipayCsv = `# 合成样本，仅用于多源对账演示；非真实账单
支付宝交易记录明细查询
账号:[synthetic@example.com]
起始时间:[2026-12-01 00:00:00]    终止时间:[2026-12-31 23:59:59]
交易时间,交易分类,交易对方,对方账号,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,商家订单号,备注
2026-12-08 10:15:00,学习/文具,山间书店,shop@example.com,图书,支出,18.00,余额,交易成功,ALI20261208001,MS20261208001,
2026-12-20 15:00:00,其他,某商家,merchant@example.com,原路退款,收入,20.00,余额,退款成功,ALI20261220001,MS20261220001,
`
