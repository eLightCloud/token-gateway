package service

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
)

func operationsAlertText(key string, args ...map[string]any) string {
	return i18n.Translate("", "operations_alert."+key, args...)
}

// The relay health check is a boolean signal. Only measurements from the
// request window or the resource sampler belong in a recipient's email.
func (a operationsAlert) mail(node string) (string, common.EmailBrief) {
	name, scope, _ := strings.Cut(a.Key, ":")
	if strings.HasPrefix(name, "Disk ") {
		name, scope = "Disk", strings.TrimPrefix(a.Key, "Disk ")
	}
	args := map[string]any{"Node": node, "Requests": a.Requests, "Failures": a.Failures, "Min": relayAlertMinRequests, "Percent": relayAlertFailurePercent}
	var title string
	status := "active"
	if a.Recovery {
		status = "cleared"
	}
	var brief common.EmailBrief
	var rule string
	switch name {
	case "relay_failures":
		rate := operationsAlertText("no_requests")
		if a.Requests > 0 {
			rate = fmt.Sprintf("%.1f%%", float64(a.Failures)*100/float64(a.Requests))
		}
		args["Rate"] = rate
		title = operationsAlertText("relay_title", args)
		brief.Summary = operationsAlertText("relay_window", args)
		if a.Recovery && a.Requests < relayAlertMinRequests {
			title = operationsAlertText("relay_small_title")
			brief.Summary = operationsAlertText("relay_small_window", args)
		}
		brief.Metrics = []common.EmailMetric{
			{Label: operationsAlertText("service_rate"), Value: rate},
			{Label: operationsAlertText("service_count"), Value: fmt.Sprint(a.Failures)},
			{Label: operationsAlertText("requests"), Value: fmt.Sprint(a.Requests)},
		}
		rule = operationsAlertText("relay_rule", args)
	case "model_unavailable":
		args["Model"] = scope
		brief.Summary = operationsAlertText("model_window", args)
		rule = operationsAlertText("model_rule")
	case "usage_log_write", "audit_log_write", "billing_conflict":
		brief.Summary = operationsAlertText("fault_window", args)
	case "CPU", "Memory", "Disk":
		usage := fmt.Sprintf("%.1f%%", a.Value)
		title = fmt.Sprintf("%s %s", operationsAlertText(name), usage)
		brief.Metrics = []common.EmailMetric{
			{Label: operationsAlertText("usage"), Value: usage},
			{Label: operationsAlertText(status + "_threshold"), Value: fmt.Sprintf("%.1f%%", a.Threshold)},
		}
		if a.Recovery {
			brief.Summary = operationsAlertText("resource_cleared", args)
		} else {
			brief.Summary = operationsAlertText("resource_active", args)
		}
		if a.ResourceDetail != "" {
			brief.Details = append(brief.Details, common.EmailDetail{Label: operationsAlertText("resource_sample"), Text: a.ResourceDetail})
		} else if scope != "" {
			brief.Details = append(brief.Details, common.EmailDetail{Label: operationsAlertText("path"), Text: scope})
		}
	default:
		if a.Recovery {
			brief.Summary = operationsAlertText("health_cleared", args)
		} else {
			brief.Summary = operationsAlertText(name+"_summary", args)
		}
	}
	if (name == "relay_failures" || name == "model_unavailable") && !a.ObservedAt.IsZero() {
		start := a.WindowStart
		if start.IsZero() {
			start = a.ObservedAt.Add(-5 * time.Minute)
		}
		brief.ActionLabel = operationsAlertText("view_logs")
		brief.ActionURL = operationsLogWindowURL(start, a.ObservedAt)
	}
	if rule != "" {
		brief.Details = append(brief.Details, common.EmailDetail{Label: operationsAlertText("rule"), Text: rule})
	}
	if !a.ObservedAt.IsZero() {
		observed := a.ObservedAt.In(operationsLocation).Format("2006-01-02 15:04:05 -07:00")
		if !a.Since.IsZero() && !a.Since.Equal(a.ObservedAt) {
			observed = operationsAlertText("observation_span", map[string]any{"Start": a.Since.In(operationsLocation).Format("2006-01-02 15:04:05 -07:00"), "End": observed})
		}
		brief.Details = append(brief.Details, common.EmailDetail{Label: operationsAlertText("observed"), Text: observed})
	}
	if title == "" {
		title = operationsAlertText(name)
	}
	return operationsAlertText(status, map[string]any{"Event": title}), brief
}

func operationsEmergencyMail(node string, batch []operationsAlert) (common.EmailKind, string, string) {
	kind := common.EmailRecovery
	var body strings.Builder
	var subject string
	active := 0
	for _, alert := range batch {
		if !alert.Recovery {
			active++
			kind = common.EmailEmergencyAlert
		}
		var brief common.EmailBrief
		subject, brief = alert.mail(node)
		if len(batch) > 1 {
			body.WriteString("<h2>" + html.EscapeString(subject) + "</h2>")
		}
		body.WriteString(brief.HTML())
	}
	if len(batch) > 1 {
		key := "batch_mixed"
		if active == 0 {
			key = "batch_cleared"
		} else if active == len(batch) {
			key = "batch_active"
		}
		counts := map[string]any{"Node": node, "Total": len(batch), "Active": active, "Cleared": len(batch) - active}
		subject = operationsAlertText(key, counts)
		overview := common.EmailBrief{Summary: operationsAlertText("batch_summary", counts)}
		return kind, subject, overview.HTML() + body.String()
	}
	return kind, subject, body.String()
}
