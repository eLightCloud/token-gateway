package service

import (
	"archive/zip"
	"compress/flate"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/shopspring/decimal"
)

const monthlyBillPartRows = 500_000

var monthlyCustomerColumns = []string{"时间（北京时间）", "日志 ID", "客户 ID", "用户名", "客户名称", "账号类型", "模型", "请求 ID", "输入 Token", "输出 Token", "总 Token", "消费 USD", "退款 USD", "净消费 USD", "结算核对", "已核对消费 USD"}
var monthlyChannelColumns = []string{"时间（北京时间）", "快照明细 ID", "渠道 ID", "渠道名称", "模型", "请求 ID", "上游请求 ID", "输入 Token", "输出 Token", "总 Token", "消费 USD"}

func MonthlyBillName(kind, month string) string {
	if kind == "customer" {
		return month + "-客户账单"
	}
	return month + "-上游渠道账单"
}

type monthlyTotals struct {
	Requests, Prompt, Completion, Refunds, Pending, Linked, Free, Parts int64
	Spend, Returned, Review                                             decimal.Decimal
}

func (t *monthlyTotals) add(row model.MonthlyBillRow, amount decimal.Decimal) {
	if row.Refund {
		t.Refunds++
		t.Returned = t.Returned.Add(amount)
		return
	}
	t.Requests++
	t.Prompt += row.Prompt
	t.Completion += row.Completion
	t.Spend = t.Spend.Add(amount)
	if row.Status == "待核对" {
		t.Pending++
		t.Review = t.Review.Add(amount)
	}
	if row.Upstream != "" {
		t.Linked++
	}
	if row.Quota == 0 {
		t.Free++
	}
}

type monthlyReport struct {
	customer       bool
	start          time.Time
	catalog        model.MonthlyBillCatalog
	all, customers monthlyTotals
	byKind         map[string]*monthlyTotals
	accounts       map[int]*monthlyTotals
	models         map[string]*monthlyTotals
	days           []monthlyTotals
}

type monthlyArchive struct {
	monthlyReport
	archive            *zip.Writer
	detail, exceptions *csv.Writer
	exceptionFile      *os.File
	day, rows          int
	part               string
}

// WriteMonthlyBill only retains summary groups and the current CSV buffers.
// Each detail part is compressed directly into the HTTP response. Only the
// optional customer exception extract needs a private scratch file.
func WriteMonthlyBill(ctx context.Context, dst io.Writer, kind string, start time.Time, until int64) error {
	out := &monthlyArchive{archive: zip.NewWriter(dst)}
	out.customer, out.start = kind == "customer", start
	out.archive.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestSpeed)
	})
	defer func() {
		if f := out.exceptionFile; f != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	err := model.StreamMonthlyBill(ctx, kind, start.Unix(), until, out.begin, out.writeRow)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if out.detail == nil {
		if err = out.startPart(0); err != nil {
			return err
		}
	}
	out.detail.Flush()
	if err = out.detail.Error(); err != nil {
		return err
	}
	if out.exceptions != nil {
		out.exceptions.Flush()
		if err = out.exceptions.Error(); err != nil {
			return err
		}
		if _, err = out.exceptionFile.Seek(0, io.SeekStart); err != nil {
			return err
		}
		file, err := out.archive.Create("待核对及退款（明细摘录）.csv")
		if err != nil {
			return err
		}
		if _, err = io.Copy(file, out.exceptionFile); err != nil {
			return err
		}
	}
	book, err := out.archive.CreateHeader(&zip.FileHeader{Name: MonthlyBillName(kind, start.Format("2006-01")) + "汇总.xlsx", Method: zip.Store})
	if err != nil {
		return err
	}
	if err = out.writeWorkbook(ctx, book); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return out.archive.Close()
}

func (out *monthlyArchive) begin(catalog model.MonthlyBillCatalog) error {
	out.catalog = catalog
	if catalog.Until <= out.start.Unix() || catalog.Until > out.start.AddDate(0, 1, 0).Unix() {
		return model.ErrChannelBillVersionChanged
	}
	out.days = make([]monthlyTotals, (catalog.Until-out.start.Unix()+86399)/86400)
	out.accounts = make(map[int]*monthlyTotals)
	out.models = make(map[string]*monthlyTotals)
	out.byKind = make(map[string]*monthlyTotals)
	for id, u := range catalog.Users {
		if out.customer && u.Kind != "管理账号" {
			out.accounts[id] = &monthlyTotals{}
		}
	}
	return nil
}

func newMonthlyCSV(w io.Writer, columns []string) (*csv.Writer, error) {
	if _, err := io.WriteString(w, "\xef\xbb\xbf"); err != nil {
		return nil, err
	}
	c := csv.NewWriter(w)
	c.UseCRLF = true
	return c, c.Write(columns)
}

func (out *monthlyArchive) startPart(day int) error {
	if out.detail != nil {
		out.detail.Flush()
		if err := out.detail.Error(); err != nil {
			return err
		}
	}
	out.day, out.rows = day, 0
	out.days[day].Parts++
	out.all.Parts++
	out.part = fmt.Sprintf("%s_%02d.csv", out.start.AddDate(0, 0, day).Format(time.DateOnly), out.days[day].Parts)
	file, err := out.archive.Create("逐请求明细/" + out.part)
	if err != nil {
		return err
	}
	columns := monthlyChannelColumns
	if out.customer {
		columns = monthlyCustomerColumns
	}
	out.detail, err = newMonthlyCSV(file, columns)
	return err
}

func (out *monthlyArchive) writeException(fields []string) error {
	if out.exceptions == nil {
		file, err := os.CreateTemp("", "monthly-bill-exceptions-*.csv")
		if err != nil {
			return err
		}
		out.exceptionFile = file
		out.exceptions, err = newMonthlyCSV(file, append(monthlyCustomerColumns, "明细文件"))
		if err != nil {
			return err
		}
	}
	return out.exceptions.Write(append(fields, out.part))
}

func monthlyGroup[K comparable](groups map[K]*monthlyTotals, key K) *monthlyTotals {
	if groups[key] == nil {
		groups[key] = &monthlyTotals{}
	}
	return groups[key]
}

func (report *monthlyReport) user(id int) model.MonthlyBillUser {
	if user, ok := report.catalog.Users[id]; ok {
		return user
	}
	return model.MonthlyBillUser{Kind: "历史账号"}
}

func monthlyCSVIdentifier(value string) string {
	// Excel rounds long numeric IDs and strips leading zeroes.
	if len(value) > 0 && (len(value) > 14 || value[0] == '0') && strings.Trim(value, "0123456789") == "" {
		return "'" + value
	}
	return common.BillingCSVText(value)
}

func monthlyUSD(amount decimal.Decimal) string {
	s := amount.StringFixed(8)
	return strings.TrimSuffix(s, "00")
}

func (out *monthlyArchive) writeRow(row model.MonthlyBillRow) error {
	if row.At < out.start.Unix() || row.At >= out.catalog.Until || !row.QuotaPerUSD.IsPositive() ||
		row.Prompt < 0 || row.Completion < 0 || row.Prompt > math.MaxInt64-row.Completion ||
		out.all.Prompt+out.all.Completion > math.MaxInt64-row.Prompt-row.Completion ||
		(!row.Refund && row.Quota < 0) || (row.Refund && !out.customer) {
		return errors.New("invalid monthly bill row")
	}
	day := int((row.At - out.start.Unix()) / 86400)
	if day < out.day {
		return errors.New("monthly bill rows out of order")
	}
	if out.detail == nil || day != out.day || out.rows == monthlyBillPartRows {
		if err := out.startPart(day); err != nil {
			return err
		}
	}
	if row.Model == "" {
		row.Model = "未记录模型"
	}
	// Preserve the platform's daily conversion precision until presentation.
	amount := decimal.NewFromInt(row.Quota).Abs().DivRound(row.QuotaPerUSD, 18)
	out.all.add(row, amount)
	out.days[day].add(row, amount)
	monthlyGroup(out.models, row.Model).add(row, amount)
	identity := row.ChannelID
	if out.customer {
		identity = row.UserID
	}
	monthlyGroup(out.accounts, identity).add(row, amount)

	id := ""
	if row.ID != 0 {
		id = monthlyCSVIdentifier(strconv.FormatInt(row.ID, 10))
	}
	fields := make([]string, 0, 17)
	fields = append(fields, common.BillingReportTime(row.At), id, strconv.Itoa(identity))
	if out.customer {
		u := out.user(identity)
		monthlyGroup(out.byKind, u.Kind).add(row, amount)
		if u.Kind == "直属客户" || u.Kind == "代理客户" {
			out.customers.add(row, amount)
		}
		fields = append(fields, common.BillingCSVText(u.Username), common.BillingCSVText(u.DisplayName), u.Kind)
	} else {
		fields = append(fields, common.BillingCSVText(out.catalog.Channels[identity]))
	}
	fields = append(fields, common.BillingCSVText(row.Model), monthlyCSVIdentifier(row.Request))
	if !out.customer {
		fields = append(fields, monthlyCSVIdentifier(row.Upstream))
	}
	fields = append(fields, strconv.FormatInt(row.Prompt, 10), strconv.FormatInt(row.Completion, 10), strconv.FormatInt(row.Prompt+row.Completion, 10))
	value := monthlyUSD(amount)
	if !out.customer {
		fields = append(fields, value)
	} else {
		const zero = "0.000000"
		spend, refund, net, checked := value, zero, value, value
		if row.Refund {
			spend, refund, net, checked = zero, value, monthlyUSD(amount.Neg()), zero
		} else if row.Status == "待核对" {
			checked = zero
		}
		fields = append(fields, spend, refund, net, row.Status, checked)
		if row.Refund || row.Status == "待核对" {
			if err := out.writeException(fields); err != nil {
				return err
			}
		}
	}
	out.rows++
	return out.detail.Write(fields)
}
