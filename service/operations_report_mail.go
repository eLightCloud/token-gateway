package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

type operationsReportTotals struct {
	AttemptFailures, Recovered, Requests, Failures, ServiceFailures int64
}

type operationsModelFailure struct {
	Model, ExampleRequestID string
	Failures                int64
}

type operationsReportFacts struct {
	Totals                     operationsReportTotals
	Affected, Pending, Dropped int64
	Node                       string
	Started                    time.Time
	Sample                     *operationsSample
	Models                     []operationsModelFailure
	Channels                   []struct {
		Status int
		Count  int64
	}
	Deliveries []struct {
		Status string
		Count  int64
	}
	RecentTasks []model.SystemTask
}

type operationsMailLanguage string

func (lang operationsMailLanguage) text(key string, data ...map[string]any) string {
	return i18n.Translate(string(lang), "operations_mail."+key, data...)
}

// All supported report languages use comma grouping for whole counts.
var operationsReportNumbers = message.NewPrinter(language.English)

func operationsReportCount(n int64) string { return operationsReportNumbers.Sprintf("%d", n) }

func operationsAccountMail(user model.User, facts *operationsUserFacts, day string, now time.Time) (bool, string, string) {
	risk, reason := operationsAccountRisk(user, facts, now)
	if facts.Account.Quota <= 0 && facts.Failures == 0 && !risk {
		return false, "", ""
	}
	lang := operationsMailLanguage(user.GetSetting().Language)
	figures := map[string]any{"Day": day, "Requests": operationsReportCount(facts.Requests), "Failures": operationsReportCount(facts.Failures)}
	subject := lang.text("account_subject", figures)
	summary := lang.text("account_summary", map[string]any{"Account": user.Username, "At": now.In(operationsLocation).Format("2006-01-02 15:04 UTC+08:00")})
	if risk {
		subject = lang.text("account_risk_subject", map[string]any{"Day": day, "Reason": lang.text(reason)})
	}
	usage := logger.FormatQuota(facts.Account.Quota)
	if !common.LogConsumeEnabled {
		usage = lang.text("spend_unavailable")
	}
	brief := common.EmailBrief{
		Summary: summary,
		Metrics: []common.EmailMetric{
			{Label: lang.text("balance"), Value: logger.FormatQuota(user.Quota)},
			{Label: lang.text("consumption"), Value: usage},
			{Label: lang.text("requests"), Value: operationsReportCount(facts.Requests)},
			{Label: lang.text("failures"), Value: operationsReportCount(facts.Failures)},
		},
		ActionLabel: lang.text("view_logs"), ActionURL: operationsLogURL(day),
	}
	if facts.Failures > 0 {
		lines := []string{lang.text("failure_breakdown", map[string]any{"Service": operationsReportCount(facts.ServiceFailures), "Usage": operationsReportCount(max(0, facts.Failures-facts.ServiceFailures))})}
		for _, category := range []string{"parameters", "quota", "permissions", "usage_other"} {
			if count := facts.Reasons[category]; count > 0 {
				lines = append(lines, lang.text(category)+"  "+operationsReportCount(count))
			}
		}
		brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("failure_details"), Text: strings.Join(lines, "\n")})
	}
	if len(facts.Subscriptions) > 0 {
		var lines []string
		for _, sub := range facts.Subscriptions[:min(10, len(facts.Subscriptions))] {
			remaining := lang.text("unlimited")
			if sub.AmountTotal > 0 {
				remaining = logger.FormatQuota(max(0, sub.AmountTotal-sub.AmountUsed))
			}
			lines = append(lines, lang.text("subscription_line", map[string]any{"ID": sub.Id, "Remaining": remaining, "At": time.Unix(sub.EndTime, 0).In(operationsLocation).Format("2006-01-02 15:04 UTC+08:00")}))
		}
		if len(facts.Subscriptions) > 10 {
			lines = append(lines, lang.text("other_subscriptions", map[string]any{"Count": len(facts.Subscriptions) - 10}))
		}
		brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("subscriptions"), Text: strings.Join(lines, "\n")})
	}
	note := lang.text("partial")
	if !common.LogConsumeEnabled {
		note += " " + lang.text("logging_off")
	}
	brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("coverage"), Text: note})
	return true, subject, brief.HTML()
}

func operationsAdminMail(day, warning string, f operationsReportFacts) (string, string) {
	lang := operationsMailLanguage(common.DefaultLanguage)
	t := f.Totals
	data := map[string]any{"Day": day, "Requests": operationsReportCount(t.Requests), "Failures": operationsReportCount(t.Failures), "Recovered": operationsReportCount(t.Recovered), "Attempts": operationsReportCount(t.AttemptFailures)}
	brief := common.EmailBrief{
		Summary: lang.text("routing_summary", data),
		Metrics: []common.EmailMetric{
			{Label: lang.text("requests"), Value: operationsReportCount(t.Requests)},
			{Label: lang.text("failures"), Value: operationsReportCount(t.Failures)},
			{Label: lang.text("service_failures"), Value: operationsReportCount(t.ServiceFailures)},
			{Label: lang.text("affected_accounts"), Value: operationsReportCount(f.Affected)},
		},
		ActionLabel: lang.text("view_logs"), ActionURL: operationsLogURL(day),
	}
	if f.Dropped > 0 || strings.Contains(warning, "Consumption logs disabled") || strings.Contains(warning, errOperationsSubscriptionCapacity.Error()) {
		brief.Summary += " " + lang.text("coverage_gap")
	}
	var lines []string
	for _, row := range f.Models {
		name := row.Model
		if name == "" {
			name = lang.text("unknown_model")
		}
		line := lang.text("model_line", map[string]any{"Name": name, "Failures": operationsReportCount(row.Failures)})
		if row.ExampleRequestID != "" {
			line += " · " + row.ExampleRequestID
		}
		lines = append(lines, line)
	}
	if len(lines) > 0 {
		brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("models"), Text: strings.Join(lines, "\n")})
	}
	lines = nil
	for _, row := range f.Channels {
		var label string
		switch row.Status {
		case common.ChannelStatusEnabled:
			label = lang.text("enabled")
		case common.ChannelStatusManuallyDisabled:
			label = lang.text("manual_off")
		case common.ChannelStatusAutoDisabled:
			label = lang.text("auto_off")
		default:
			label = lang.text("other_status", map[string]any{"Status": row.Status})
		}
		lines = append(lines, label+"  "+operationsReportCount(row.Count))
	}
	if len(lines) > 0 {
		brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("channels"), Text: strings.Join(lines, "\n")})
	}
	lines = []string{lang.text("pending_summaries", map[string]any{"Count": operationsReportCount(f.Pending)})}
	for _, row := range f.Deliveries {
		label := row.Status
		switch label {
		case "pending", "preview", "failed", "sending", "accepted", "unknown", "skipped":
			label = lang.text("delivery_" + label)
		}
		lines = append(lines, label+"  "+operationsReportCount(row.Count))
	}
	brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("deliveries"), Text: strings.Join(lines, "\n")})
	if f.Sample != nil {
		lines = nil
		for _, row := range f.Sample.Resources {
			value := lang.text("unavailable")
			if row.Valid {
				value = fmt.Sprintf("%.1f%%", row.Value)
			}
			lines = append(lines, row.Name+"  "+value)
		}
		if len(lines) > 0 {
			brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("resources", map[string]any{"At": f.Sample.At.In(operationsLocation).Format("2006-01-02 15:04 UTC+08:00")}), Text: strings.Join(lines, "\n")})
		}
	}
	if len(f.RecentTasks) > 0 {
		lines = nil
		for _, task := range f.RecentTasks {
			lines = append(lines, task.Type)
		}
		brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("tasks"), Text: strings.Join(lines, "\n")})
	}
	// Warning is stored in the existing bilingual format so previously prepared days remain readable.
	note := strings.NewReplacer("调用统计可能不完整 / Request statistics may be incomplete", lang.text("partial"),
		"消费日志未启用 / Consumption logs disabled", lang.text("logging_off"),
		errOperationsSubscriptionCapacity.Error(), lang.text("subscription_capacity")).Replace(warning)
	lines = nil
	if note != "" {
		lines = append(lines, note)
	}
	if !f.Started.IsZero() {
		lines = append(lines, lang.text("node_coverage", map[string]any{"Node": f.Node, "At": f.Started.In(operationsLocation).Format("2006-01-02 15:04 UTC+08:00"), "Dropped": operationsReportCount(f.Dropped)}))
	}
	if len(lines) > 0 {
		brief.Details = append(brief.Details, common.EmailDetail{Label: lang.text("coverage"), Text: strings.Join(lines, "\n")})
	}
	return lang.text("admin_subject", data), brief.HTML()
}
