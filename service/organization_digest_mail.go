package service

import (
	"cmp"
	"fmt"
	"html"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/shopspring/decimal"
)

// Keep each part below the mail renderer's 64 KiB input limit and MySQL TEXT.
// A continued table repeats its organization, column labels and subtotal.
func organizationDigestMail(report *model.OrganizationDigest) []model.OperationsDelivery {
	lang := operationsMailLanguage(cmp.Or(common.DefaultLanguage, "zh-CN"))
	day := report.At.Format("2006-01-02")
	subject := lang.text("digest_subject", map[string]any{"Day": day})
	scale := decimal.NewFromFloat(common.QuotaPerUnit)
	balance := func(amount decimal.Decimal) string { return amount.DivRound(scale, 2).StringFixed(2) }
	labels := []string{lang.text("digest_today"), lang.text("digest_week"), lang.text("digest_month"), lang.text("digest_balance")}
	brief := common.EmailBrief{
		Summary: lang.text("digest_as_of", map[string]any{"At": report.At.Format("2006-01-02 15:04:05"), "Count": len(report.Groups)}),
		Metrics: []common.EmailMetric{
			{Label: labels[0], Value: operationsReportCount(report.Today)},
			{Label: labels[1], Value: operationsReportCount(report.Week)},
			{Label: labels[2], Value: operationsReportCount(report.Month)},
			{Label: labels[3], Value: balance(report.Balance)},
		},
	}
	intro := brief.HTML() + "<p>" + html.EscapeString(lang.text("digest_scope")) + "</p>"
	if report.Partial {
		intro += "<p><strong>" + html.EscapeString(lang.text("digest_partial")) + "</strong></p>"
	}
	if len(report.Groups) == 0 {
		intro += "<p>" + html.EscapeString(lang.text("digest_empty")) + "</p>"
	}
	var pages []string
	var page strings.Builder
	page.WriteString(intro)
	for _, group := range report.Groups {
		var header strings.Builder
		header.WriteString("<h2>" + html.EscapeString(group.Name) + "</h2>" + `<table class="digest-grid"><thead><tr><th class="digest-name">` + html.EscapeString(lang.text("digest_member")) + "</th>")
		for _, label := range labels {
			header.WriteString(`<th class="digest-number">` + html.EscapeString(label) + "</th>")
		}
		header.WriteString("</tr></thead><tbody>")
		header.WriteString(organizationDigestTableRow(lang.text("digest_subtotal"), group.OrganizationDigestAmounts, balance(group.Balance), true))
		if page.Len()+header.Len() > 52<<10 {
			pages = append(pages, page.String())
			page.Reset()
			page.WriteString(intro)
		}
		page.WriteString(header.String())
		for _, member := range group.Members {
			amount := "—"
			if member.Current {
				amount = balance(member.Balance)
			}
			row := organizationDigestTableRow(member.Name, member.OrganizationDigestAmounts, amount, false)
			if page.Len()+len(row) > 56<<10 {
				page.WriteString("</tbody></table>")
				pages = append(pages, page.String())
				page.Reset()
				page.WriteString(intro)
				page.WriteString(header.String())
			}
			page.WriteString(row)
		}
		page.WriteString("</tbody></table>")
	}
	pages = append(pages, page.String())
	deliveries := make([]model.OperationsDelivery, len(pages))
	for index, body := range pages {
		title := subject
		if len(pages) > 1 {
			title += fmt.Sprintf(" (%d/%d)", index+1, len(pages))
		}
		deliveries[index] = model.OperationsDelivery{
			Key: fmt.Sprintf("%s:org-digest:%06d", day, index+1), Day: day, Kind: model.OrganizationDigestKind,
			Status: "pending", Subject: title, Body: body, TemplateVersion: model.OperationsTemplateVersion,
		}
	}
	return deliveries
}

func organizationDigestTableRow(name string, amounts model.OrganizationDigestAmounts, balance string, subtotal bool) string {
	cell := "td"
	if subtotal {
		cell = "th"
	}
	var row strings.Builder
	row.WriteString("<tr><" + cell + ` class="digest-name">` + html.EscapeString(name) + "</" + cell + ">")
	for _, value := range []string{operationsReportCount(amounts.Today), operationsReportCount(amounts.Week), operationsReportCount(amounts.Month), balance} {
		row.WriteString("<" + cell + ` class="digest-number">` + html.EscapeString(value) + "</" + cell + ">")
	}
	row.WriteString("</tr>\n")
	return row.String()
}
