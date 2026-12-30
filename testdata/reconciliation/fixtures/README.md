# 多源对账合成夹具

本目录只包含公开合成样例，不得放入真实账单、个人标识、下载令牌或真实账本。

| 文件 | 来源 | 说明 |
|---|---|---|
| `招行储蓄卡_2026-12.pdf` | 招行储蓄卡 PDF | 期初 600.00、3 笔流水、期末 490.00；`savings.html` 为生成源 |
| `招行信用卡_2026-12.pdf` | 招行信用卡 PDF | 账单周期 2026-12、上期 0.00、本期 -90.00；`card.html` 为生成源 |
| `微信支付_2026-12.xlsx` | 微信支付 XLSX | 2 笔成功 + 1 笔关闭订单；`scripts/reconciliation-fixtures/main.go` 生成 |
| `支付宝_2026-12.csv` | 支付宝 CSV | 1 笔支出 + 1 笔退款；`scripts/reconciliation-fixtures/main.go` 生成 |

重新生成：

```bash
# XLSX 与支付宝 CSV（Go 测试镜像，含依赖）
docker run --rm -v "$PWD:/src" -v ezbookkeeping_gomod:/go/pkg/mod -w /src \
  ezbookkeeping-test-go:local go run ./scripts/reconciliation-fixtures

# 招行 PDF（宿主机有 Chromium 时；或使用其他无头浏览器打印）
chromium --headless --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/rec-pdf-chrome \
  --print-to-pdf=testdata/reconciliation/fixtures/招行储蓄卡_2026-12.pdf \
  --no-pdf-header-footer "file://$PWD/testdata/reconciliation/fixtures/savings.html"
chromium --headless --no-sandbox --disable-gpu \
  --user-data-dir=/tmp/rec-pdf-chrome \
  --print-to-pdf=testdata/reconciliation/fixtures/招行信用卡_2026-12.pdf \
  --no-pdf-header-footer "file://$PWD/testdata/reconciliation/fixtures/card.html"
```
