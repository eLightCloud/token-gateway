package service

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// The workbook is a snapshot of the same rows as the CSVs. Write numbers as
// numbers, and all identifiers/names as literal values (never formulas).
type monthlyWorkbook struct {
	*excelize.File
	title, note, header, number, money, date, sumNumber, sumMoney int
}

func (w *monthlyWorkbook) styles() error {
	count, dollars, date := "#,##0", "#,##0.000000##", "yyyy-mm-dd"
	for _, item := range []struct {
		id          *int
		format      *string
		size        float64
		color, fill string
		bold        bool
	}{
		{&w.title, nil, 14, "18374A", "", true},
		{&w.note, nil, 10, "425C6E", "", false},
		{&w.header, nil, 10, "18374A", "F2F2F2", true},
		{&w.number, &count, 10, "152433", "", false},
		{&w.money, &dollars, 10, "152433", "", false},
		{&w.date, &date, 10, "152433", "", false},
		{&w.sumNumber, &count, 10, "18374A", "EDF7F6", true},
		{&w.sumMoney, &dollars, 10, "18374A", "EDF7F6", true},
	} {
		style := excelize.Style{Font: &excelize.Font{Family: "Helvetica Neue", Size: item.size, Color: item.color, Bold: item.bold},
			CustomNumFmt: item.format, Alignment: &excelize.Alignment{Vertical: "center"}}
		if item.fill != "" {
			style.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{item.fill}}
		}
		if item.id == &w.header {
			style.Alignment.Horizontal = "center"
		}
		if item.id == &w.title {
			style.Border = []excelize.Border{{Type: "bottom", Color: "7299A4", Style: 1}}
		}
		id, err := w.NewStyle(&style)
		if err != nil {
			return err
		}
		*item.id = id
	}
	return nil
}

type monthlySheet struct {
	*monthlyWorkbook
	stream *excelize.StreamWriter
	err    error
}

func (s *monthlySheet) row(r int, values ...any) {
	if s.err != nil {
		return
	}
	height := float64(16)
	if r == 2 {
		height = 25
	}
	s.err = s.stream.SetRow("B"+strconv.Itoa(r), values, excelize.RowOpts{Height: height})
}

func (s *monthlySheet) heading(r int, labels ...string) {
	values := make([]any, len(labels))
	for i, label := range labels {
		values[i] = excelize.Cell{StyleID: s.header, Value: label}
	}
	s.row(r, values...)
}

func (s *monthlySheet) text(r int, value string) {
	s.row(r, excelize.Cell{StyleID: s.note, Value: value})
}

func (s *monthlySheet) finish() error {
	if s.err != nil {
		return s.err
	}
	return s.stream.Flush()
}

func (w *monthlyWorkbook) sheet(name, title, note string, widths []float64) (*monthlySheet, error) {
	if name == "月度汇总" {
		if err := w.SetSheetName("Sheet1", name); err != nil {
			return nil, err
		}
	} else if _, err := w.NewSheet(name); err != nil {
		return nil, err
	}
	hide := false
	if err := w.SetSheetView(name, 0, &excelize.ViewOptions{ShowGridLines: &hide}); err != nil {
		return nil, err
	}
	sw, err := w.NewStreamWriter(name)
	if err != nil {
		return nil, err
	}
	for i, width := range append([]float64{3}, widths...) {
		if err := sw.SetColWidth(i+1, i+1, width); err != nil {
			return nil, err
		}
	}
	if name != "月度汇总" {
		if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 7, ActivePane: "bottomLeft", TopLeftCell: "A8"}); err != nil {
			return nil, err
		}
	}
	end, err := excelize.CoordinatesToCellName(len(widths)+1, 2)
	if err != nil {
		return nil, err
	}
	if err := sw.MergeCell("B2", end); err != nil {
		return nil, err
	}
	s := &monthlySheet{monthlyWorkbook: w, stream: sw}
	line := make([]any, len(widths))
	for i := range line {
		line[i] = excelize.Cell{StyleID: w.title}
	}
	line[0] = excelize.Cell{StyleID: w.title, Value: title}
	s.row(2, line...)
	s.text(3, name)
	s.text(5, note)
	return s, s.err
}

func (s *monthlySheet) count(n int64) excelize.Cell {
	return excelize.Cell{StyleID: s.number, Value: n}
}

func (s *monthlySheet) usd(amount decimal.Decimal) excelize.Cell {
	return excelize.Cell{StyleID: s.money, Value: amount.Round(8).InexactFloat64()}
}

func (r *monthlyReport) writeWorkbook(ctx context.Context, dst io.Writer) error {
	book := &monthlyWorkbook{File: excelize.NewFile()}
	defer book.Close()
	if err := book.styles(); err != nil {
		return err
	}

	accountName, kind := "按渠道", "上游渠道账单"
	if r.customer {
		accountName, kind = "按客户", "客户账单"
	}
	title := "Lighting　|　" + r.start.Format("2006 年 01 月") + kind
	ids := slices.SortedFunc(maps.Keys(r.accounts), func(a, b int) int {
		return cmp.Or(r.accounts[b].Spend.Cmp(r.accounts[a].Spend), cmp.Compare(r.accounts[b].Requests, r.accounts[a].Requests), cmp.Compare(a, b))
	})
	if err := r.overview(book, title, ids); err != nil {
		return err
	}
	for _, name := range []string{accountName, "按日期", "按模型"} {
		if err := r.breakdown(ctx, book, name, title, ids); err != nil {
			return err
		}
	}
	return book.Write(dst)
}

func (r *monthlyReport) overview(book *monthlyWorkbook, title string, ids []int) error {
	note := fmt.Sprintf("北京时间 %s 至 %s　·　全平台　·　美元（USD）", r.start.Format(time.DateOnly), common.BillingReportTime(r.catalog.Until-1))
	s, err := book.sheet("月度汇总", title, note, []float64{23, 17, 22, 20, 22, 20, 20})
	if err != nil {
		return err
	}
	if r.catalog.Limited {
		s.text(6, "注意　该账期的消费日志覆盖不完整，本表仅汇总可用记录。")
	}
	last := "缺上游 ID"
	if r.customer {
		last = "净消费 USD"
	}
	s.heading(7, "统计范围", "消费请求数", "输入 Token", "输出 Token", "总 Token", "消费 USD", last)
	show := func(n int, label any, t monthlyTotals) {
		value := s.count(t.Requests - t.Linked)
		if r.customer {
			value = s.usd(t.Spend.Sub(t.Returned))
		}
		s.row(n, label, s.count(t.Requests), s.count(t.Prompt), s.count(t.Completion), s.count(t.Prompt+t.Completion), s.usd(t.Spend), value)
	}
	t := r.all
	show(8, "全平台", t)
	if r.customer {
		s.heading(10, "核对范围", "已核对笔数", "已核对 USD", "待核对笔数", "待核对 USD", "退款笔数", "退款 USD")
		s.row(11, "全平台", s.count(t.Requests-t.Pending), s.usd(t.Spend.Sub(t.Review)), s.count(t.Pending), s.usd(t.Review), s.count(t.Refunds), s.usd(t.Returned))
		s.heading(13, "账号类型", "消费请求数", "输入 Token", "输出 Token", "总 Token", "消费 USD", last)
		for i, name := range []string{"直属客户", "代理客户", "客户小计", "代理", "管理账号", "历史账号"} {
			if name == "客户小计" {
				show(i+14, name, r.customers)
				continue
			}
			if name == "历史账号" && r.byKind[name] == nil {
				continue
			}
			show(i+14, name, *monthlyGroup(r.byKind, name))
		}
		s.text(20, "客户小计包含直属客户和代理客户。净消费为消费减去当月退款，退款不冲减 Token 或消费请求数。")
		s.text(21, "已核对金额依据结算凭据、代理结算或可匹配的结算日志。待核对金额已计入消费。")
		s.text(22, "待核对及退款清单摘自逐请求明细，请勿重复相加。本表仅用于对账，不签发正式账单。")
	} else {
		s.heading(10, "关联情况", "有上游 ID", "缺上游 ID", "零金额笔数", "明细文件数", "渠道数", "模型数")
		s.row(11, "全平台", s.count(t.Linked), s.count(t.Requests-t.Linked), s.count(t.Free), s.count(t.Parts), len(ids), len(r.models))
		s.heading(13, "渠道 ID", "消费请求数", "输入 Token", "输出 Token", "总 Token", "消费 USD", last)
		for i, id := range ids[:min(5, len(ids))] {
			show(i+14, id, *r.accounts[id])
		}
		s.text(20, "上表按消费金额列出前五个渠道。完整名称和金额见“按渠道”。")
		s.text(21, "采用平台渠道账单的消费口径，排除测试、派发及退款。供应商应付金额以供应商结算单为准。")
		s.text(22, "可用本地请求 ID 关联客户明细。未记录上游请求 ID 的消费仍计入汇总。")
	}
	return s.finish()
}

func (r *monthlyReport) breakdown(ctx context.Context, book *monthlyWorkbook, name, title string, ids []int) error {
	var labels []string
	var widths []float64
	var note string
	switch name {
	case "按客户":
		labels, widths = []string{"客户 ID", "用户名", "客户名称", "账号类型"}, []float64{13, 24, 34, 15}
		note = "按账号归集，含普通账号、代理及有消费或退款的管理账号。账号信息取自导出时的目录。"
	case "按渠道":
		labels, widths = []string{"渠道 ID", "渠道名称"}, []float64{13, 78}
		note = "按渠道 ID 归集，名称取自导出时的渠道目录。相同名称的不同渠道分开统计。"
	case "按日期":
		labels, widths = []string{"日期（北京时间）"}, []float64{24}
		note = "按北京时间自然日汇总，明细按日期及序号分卷，每份 CSV 最多 500,000 条记录。"
	case "按模型":
		labels, widths = []string{"模型"}, []float64{44}
		note = "按模型名称汇总，保留零金额和按次计费的请求。"
	}
	first := len(labels)
	labels = append(labels, "消费请求数", "输入 Token", "输出 Token", "总 Token", "消费 USD")
	widths = append(widths, 16, 20, 20, 21, 20)
	if r.customer {
		labels = append(labels, "退款 USD", "净消费 USD", "已核对 USD", "待核对 USD", "待核对笔数", "退款笔数")
		widths = append(widths, 18, 20, 20, 18, 15, 13)
	} else {
		labels = append(labels, "有上游 ID", "缺上游 ID", "零金额笔数")
		widths = append(widths, 16, 16, 14)
	}
	if name == "按日期" {
		labels = append(labels, "分卷数")
		widths = append(widths, 12)
	}
	s, err := book.sheet(name, title, note, widths)
	if err != nil {
		return err
	}
	s.heading(7, labels...)
	line := 8
	write := func(t *monthlyTotals, values ...any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		values = append(values, s.count(t.Requests), s.count(t.Prompt), s.count(t.Completion), s.count(t.Prompt+t.Completion), s.usd(t.Spend))
		if r.customer {
			values = append(values, s.usd(t.Returned), s.usd(t.Spend.Sub(t.Returned)), s.usd(t.Spend.Sub(t.Review)), s.usd(t.Review), s.count(t.Pending), s.count(t.Refunds))
		} else {
			values = append(values, s.count(t.Linked), s.count(t.Requests-t.Linked), s.count(t.Free))
		}
		if name == "按日期" {
			values = append(values, s.count(t.Parts))
		}
		if t == &r.all {
			for i := first; i < len(values); i++ {
				v := values[i].(excelize.Cell)
				if v.StyleID == s.money {
					v.StyleID = s.sumMoney
				} else {
					v.StyleID = s.sumNumber
				}
				values[i] = v
			}
		}
		s.row(line, values...)
		line++
		return s.err
	}
	switch name {
	case "按日期":
		for i := range r.days {
			if err := write(&r.days[i], excelize.Cell{Value: r.start.AddDate(0, 0, i), StyleID: s.date}); err != nil {
				return err
			}
		}
	case "按模型":
		models := slices.SortedFunc(maps.Keys(r.models), func(a, b string) int {
			return cmp.Or(r.models[b].Spend.Cmp(r.models[a].Spend), cmp.Compare(a, b))
		})
		for _, model := range models {
			if err := write(r.models[model], model); err != nil {
				return err
			}
		}
	default:
		for _, id := range ids {
			if r.customer {
				user := r.user(id)
				err = write(r.accounts[id], id, user.Username, user.DisplayName, user.Kind)
			} else {
				err = write(r.accounts[id], id, r.catalog.Channels[id])
			}
			if err != nil {
				return err
			}
		}
	}
	total := make([]any, first)
	total[0] = excelize.Cell{Value: "合计", StyleID: s.sumNumber}
	if err := write(&r.all, total...); err != nil {
		return err
	}
	return s.finish()
}
