package common

import (
	"html"
	"net/url"
	"strings"
)

type EmailMetric struct{ Label, Value string }
type EmailDetail struct{ Label, Text string }

// EmailBrief is a snapshot of the facts known when a notification is prepared.
// Its semantic HTML can also be stored and inspected without the mail frame.
type EmailBrief struct {
	Summary     string
	Metrics     []EmailMetric
	Details     []EmailDetail
	ActionLabel string
	ActionURL   string
}

func (brief EmailBrief) HTML() string {
	var body strings.Builder
	if brief.Summary != "" {
		body.WriteString(`<p class="brief-summary">` + html.EscapeString(brief.Summary) + "</p>")
	}
	if len(brief.Metrics) > 0 {
		columns := 2
		if len(brief.Metrics) == 3 {
			columns = 3
		}
		body.WriteString(`<table class="brief-metrics"><tbody>`)
		for i, metric := range brief.Metrics {
			if i%columns == 0 {
				body.WriteString("<tr>")
			}
			body.WriteString(`<td class="brief-cell"><span class="brief-label">` + html.EscapeString(metric.Label) + `</span> <b class="brief-value">` + html.EscapeString(metric.Value) + "</b></td>\n")
			if (i+1)%columns == 0 || i == len(brief.Metrics)-1 {
				body.WriteString("</tr>")
			}
		}
		body.WriteString("</tbody></table>")
	}
	if link, err := url.Parse(brief.ActionURL); err == nil && (link.Scheme == "https" || link.Scheme == "http") && link.Host != "" && link.User == nil && brief.ActionLabel != "" {
		body.WriteString(`<p><a class="brief-action" href="` + html.EscapeString(link.String()) + `">` + html.EscapeString(brief.ActionLabel) + "</a></p>")
	}
	for _, detail := range brief.Details {
		if detail.Text != "" {
			body.WriteString("<details><summary>" + html.EscapeString(detail.Label) + "</summary>\n" + `<p class="brief-detail">` + strings.ReplaceAll(html.EscapeString(detail.Text), "\n", "<br>\n") + "</p></details>\n")
		}
	}
	return body.String()
}

// Mail clients frequently discard <style>. Only these template-owned styles
// are applied to body fragments; caller-supplied styles never pass through.
var emailBodyStyles = map[string]string{
	"digest-grid":   "width:100%;border-collapse:collapse;margin:0 0 20px;font-size:13px;line-height:1.45",
	"digest-name":   "padding:7px 4px;text-align:left;border-bottom:1px solid #d8e1e4;overflow-wrap:anywhere",
	"digest-number": "padding:7px 4px;text-align:right;border-bottom:1px solid #d8e1e4;font-variant-numeric:tabular-nums",
	"brief-summary": "margin:0 0 20px;color:#344452;font-size:16px;line-height:1.65",
	"brief-metrics": "width:100%;table-layout:fixed;border-collapse:collapse;margin:0 0 20px",
	"brief-cell":    "vertical-align:top;padding:14px 12px;border:1px solid #d8e1e4;background:#f5f8f8;text-align:left",
	"brief-label":   "display:block;margin-bottom:4px;font-size:13px;line-height:1.4;color:#455764",
	"brief-value":   "display:block;color:#122b34;font-family:Arial,sans-serif;font-size:22px;line-height:1.35;font-weight:700;overflow-wrap:anywhere",
	"brief-action":  "display:inline-block;padding:12px 18px;background:#164653;color:#ffffff;border-radius:5px;font-weight:600;text-decoration:none",
	"brief-detail":  "margin:0;padding:2px 0 16px;color:#465660;font-size:14px;line-height:1.65;overflow-wrap:anywhere",
}
