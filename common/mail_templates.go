package common

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"strings"

	nethtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type EmailKind string

const (
	EmailNotice           EmailKind = "notice"
	EmailAccountSummary   EmailKind = "account-summary"
	EmailOperationsReport EmailKind = "operations-report"
	EmailEmergencyAlert   EmailKind = "emergency-alert"
	EmailRecovery         EmailKind = "recovery"
	EmailQuotaWarning     EmailKind = "quota-warning"
	EmailChannelStatus    EmailKind = "channel-status"
	EmailModelUpdate      EmailKind = "model-update"
	EmailChannelTest      EmailKind = "channel-test"
	EmailVerification     EmailKind = "verification-code"
	EmailPasswordRecovery EmailKind = "password-recovery"
	EmailSecuritySetup    EmailKind = "security-setup"
	EmailSecurityChange   EmailKind = "security-change"
	EmailDeliveryTest     EmailKind = "delivery-test"
)

// All delivery paths share the same accessible, email-safe layout.
// Templates are embedded and parsed once; rendering performs no network or DB I/O.
//
//go:embed mail_templates/*.html
var emailTemplateFiles embed.FS
var emailTemplates = template.Must(template.New("mail").ParseFS(emailTemplateFiles, "mail_templates/*.html"))

const EmailTemplateVersion = 2

var emailTemplateKinds = map[EmailKind]string{
	EmailNotice: "#365664", EmailAccountSummary: "#17545e", EmailOperationsReport: "#17545e",
	EmailEmergencyAlert: "#a22d22", EmailRecovery: "#196545", EmailQuotaWarning: "#89520d",
	EmailChannelStatus: "#245678", EmailModelUpdate: "#4c4785", EmailChannelTest: "#245678",
	EmailVerification: "#365664", EmailPasswordRecovery: "#365664", EmailSecuritySetup: "#365664",
	EmailSecurityChange: "#89520d", EmailDeliveryTest: "#365664",
}

func RenderEmailTemplate(kind EmailKind, subject, content string) (string, error) {
	return renderEmailTemplate(kind, subject, content, nil)
}

func renderEmailTemplate(kind EmailKind, subject, content string, copy *SecurityLinkEmailCopy) (string, error) {
	if strings.ContainsAny(subject, "\r\n") {
		return "", fmt.Errorf("invalid email subject")
	}
	accent, ok := emailTemplateKinds[kind]
	if !ok {
		return "", fmt.Errorf("unknown email template")
	}
	body, preview, err := safeEmailContent(content)
	if err != nil {
		return "", err
	}
	name := "message"
	if copy == nil {
		copy = &SecurityLinkEmailCopy{Preview: cmp.Or(preview, subject)}
	} else {
		name = "security-link"
	}
	data := struct {
		SecurityLinkEmailCopy
		Kind                   EmailKind
		Version                int
		Subject, Brand, Accent string
		Body                   template.HTML
	}{*copy, kind, EmailTemplateVersion, subject, SystemName, accent, body}
	var output bytes.Buffer
	if err = emailTemplates.ExecuteTemplate(&output, name, data); err != nil {
		return "", fmt.Errorf("email template could not be rendered")
	}
	return output.String(), nil
}

// Existing send APIs retain a generic notification template for future callers;
// known business messages select their kind explicitly instead of guessing by subject.
func SendEmail(subject, receiver, content string) error {
	return SendNotificationEmail(EmailNotice, subject, receiver, content)
}
func SendNotificationEmail(kind EmailKind, subject, receiver, content string) error {
	rendered, err := RenderEmailTemplate(kind, subject, content)
	if err != nil {
		return err
	}
	return sendEmail(subject, receiver, rendered)
}
func DeliverConfiguredEmail(ctx context.Context, config EmailDeliveryConfig, subject, receiver, content string) (EmailDeliveryReport, error) {
	return DeliverNotificationEmail(ctx, config, EmailNotice, subject, receiver, content)
}
func DeliverNotificationEmail(ctx context.Context, config EmailDeliveryConfig, kind EmailKind, subject, receiver, content string) (EmailDeliveryReport, error) {
	rendered, err := RenderEmailTemplate(kind, subject, content)
	if err != nil {
		return EmailDeliveryReport{Code: "EMAIL_DELIVERY_FAILED"}, err
	}
	return deliverConfiguredEmail(ctx, config, subject, receiver, rendered)
}

// Existing message builders contain small HTML fragments, including security
// links and codes. Preserve their text/links while excluding active content,
// remote resources, event handlers and unsafe schemes. Never log message bodies.
func safeEmailContent(content string) (template.HTML, string, error) {
	truncated := len(content) > 64<<10
	if truncated {
		content = strings.ToValidUTF8(content[:64<<10], "�")
	}
	nodes, err := nethtml.ParseFragment(strings.NewReader(content), &nethtml.Node{Type: nethtml.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return "", "", fmt.Errorf("email content could not be rendered")
	}
	var output strings.Builder
	var preview string
	for _, node := range nodes {
		if preview == "" && node.DataAtom == atom.P && node.FirstChild != nil && node.FirstChild.Type == nethtml.TextNode {
			for _, attr := range node.Attr {
				if attr.Key == "class" && attr.Val == "brief-summary" {
					runes := []rune(node.FirstChild.Data)
					preview = string(runes[:min(160, len(runes))])
				}
			}
		}
		writeEmailNode(&output, node)
	}
	if truncated {
		output.WriteString("<p>内容已截短，请在应用内查看详情。 / Content shortened; view details in the application.</p>")
	}
	return template.HTML(output.String()), preview, nil // #nosec G203 -- allowlisted tree, attributes and schemes only.
}
func writeEmailNode(output *strings.Builder, node *nethtml.Node) {
	if node.Type == nethtml.TextNode {
		output.WriteString(html.EscapeString(node.Data))
		return
	}
	if node.Type != nethtml.ElementNode {
		return
	}
	switch node.Data {
	case "script", "style", "iframe", "object", "embed", "svg", "math", "form", "input", "button", "img", "video", "audio", "link", "meta":
		return
	}
	allowed := false
	switch node.Data {
	case "p", "br", "strong", "b", "em", "i", "a", "code", "pre", "ul", "ol", "li", "table", "thead", "tbody", "tr", "td", "th", "h1", "h2", "h3", "h4", "blockquote", "div", "span", "hr", "details", "summary":
		allowed = true
	}
	if allowed {
		output.WriteByte('<')
		output.WriteString(node.Data)
		style := ""
		switch node.Data {
		case "details":
			style = "border-top:1px solid #d8e1e4"
		case "summary":
			style = "padding:12px 0;font-weight:600;cursor:pointer;color:#184954"
		default:
			for _, attr := range node.Attr {
				if attr.Key == "class" {
					style = emailBodyStyles[attr.Val]
					break
				}
			}
		}
		if style != "" {
			output.WriteString(` style="` + style + `"`)
		}
		if node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key != "href" {
					continue
				}
				link, err := url.Parse(strings.TrimSpace(attr.Val))
				if err == nil && (link.Scheme == "https" || link.Scheme == "http") && link.Host != "" && link.User == nil {
					output.WriteString(" href=\"")
					output.WriteString(html.EscapeString(attr.Val))
					output.WriteString("\" rel=\"noreferrer noopener\"")
				}
				break
			}
		}
		output.WriteByte('>')
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeEmailNode(output, child)
	}
	if allowed && node.Data != "br" && node.Data != "hr" {
		output.WriteString("</")
		output.WriteString(node.Data)
		output.WriteByte('>')
	}
}
