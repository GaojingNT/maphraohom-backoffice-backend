// Package mailer renders and sends the app's notification emails: one
// layout (logo, title, details, button, footer) for every message.
package mailer

import (
	_ "embed"
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gopkg.in/gomail.v2"
	"maphraohom.app/maphraohom-backoffice/config"
)

// logo is attached to each email and shown inline (cid:), so it appears
// without the reader having to allow remote images.
//
//go:embed logo.png
var logo []byte

const logoCID = "logo.png"

// Message is an email ready to send. Text is the plain-text alternative: a
// message with only HTML is more likely to be filed as spam.
type Message struct {
	Subject string
	HTML    string
	Text    string
}

// Tone colours the status label and the reason box.
type Tone struct{ Color, Background string }

var (
	ToneInfo    = Tone{"#2f6b45", "#edf5f0"}
	ToneSuccess = Tone{"#2e7d32", "#eaf6ec"}
	ToneWarning = Tone{"#8a5a00", "#fff6e5"}
	ToneDanger  = Tone{"#b3261e", "#fdecea"}
)

// Row is one line of the details table.
type Row struct{ Label, Value string }

// Item is one line of the goods table.
type Item struct{ Name, Quantity, Amount string }

// Content is what an email says. Every field is plain text — Render escapes
// it — and empty ones are left out.
type Content struct {
	Subject  string
	Tone     Tone
	Status   string // short label above the title
	Title    string
	Greeting string // "เรียน …"
	Intro    string
	Rows     []Row
	Items    []Item
	Reason   string
	Closing  []string
	// The button, left out without a Link.
	LinkLabel string
	Link      string
}

// Link joins the app's public address and a path; "" when the address isn't
// set — a bare path would be a broken link and a strong spam signal.
func Link(frontendURL, path string) string {
	base := strings.TrimRight(strings.TrimSpace(frontendURL), "/")
	if base == "" {
		return ""
	}
	return base + path
}

// Baht is an amount as "฿1,260.00".
func Baht(v decimal.Decimal) string {
	s := v.Abs().StringFixed(2)
	whole, cents := s[:len(s)-3], s[len(s)-3:]
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if v.IsNegative() {
		return "-฿" + whole + cents
	}
	return "฿" + whole + cents
}

const footer = "อีเมลฉบับนี้ส่งโดยอัตโนมัติจากระบบมะพร้าวหอม Backoffice กรุณาอย่าตอบกลับ"

// Render builds both parts of the email. Mail clients drop <style> blocks
// and modern CSS, hence tables and inline styles.
func Render(c Content) Message {
	return Message{Subject: c.Subject, HTML: renderHTML(c), Text: renderText(c)}
}

func renderHTML(c Content) string {
	var b strings.Builder
	esc := html.EscapeString
	fmt.Fprintf(&b, `<!DOCTYPE html>
<html lang="th"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title></head>
<body style="margin:0;padding:0;background:#f3f5f3">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background:#f3f5f3"><tr><td align="center" style="padding:24px 12px">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#ffffff;border:1px solid #dfe5e0;font-family:'Noto Sans Thai',Tahoma,Arial,sans-serif;font-size:15px;line-height:1.6;color:#1f2a23">
<tr><td align="center" style="padding:24px 24px 18px;border-bottom:3px solid #3f6f4f"><img src="cid:%s" width="136" height="80" alt="มะพร้าวหอม อัมพวา" style="display:block;border:0"></td></tr>
<tr><td style="padding:28px 28px 8px">`, esc(c.Subject), logoCID)
	if c.Status != "" {
		fmt.Fprintf(&b, `<span style="display:inline-block;padding:3px 10px;background:%s;color:%s;font-size:13px;font-weight:bold">%s</span>`, c.Tone.Background, c.Tone.Color, esc(c.Status))
	}
	fmt.Fprintf(&b, `<h1 style="margin:10px 0 16px;font-size:20px;line-height:1.4;color:#1f2a23">%s</h1>`, esc(c.Title))
	for _, p := range []string{c.Greeting, c.Intro} {
		if p != "" {
			fmt.Fprintf(&b, `<p style="margin:0 0 12px">%s</p>`, esc(p))
		}
	}
	if len(c.Rows) > 0 {
		b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:8px 0 18px;border-top:1px solid #dfe5e0">`)
		for _, r := range c.Rows {
			fmt.Fprintf(&b, `<tr><td valign="top" style="width:92px;padding:9px 12px 9px 0;border-bottom:1px solid #dfe5e0;color:#5c6a61">%s</td><td valign="top" style="padding:9px 0;border-bottom:1px solid #dfe5e0;font-weight:bold">%s</td></tr>`, esc(r.Label), esc(r.Value))
		}
		b.WriteString(`</table>`)
	}
	if len(c.Items) > 0 {
		const th = `<th align="%s" style="padding:8px 10px;background:#3f6f4f;color:#ffffff;font-size:13px">%s</th>`
		b.WriteString(`<table width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 18px;border-collapse:collapse;font-size:14px"><tr>`)
		fmt.Fprintf(&b, th+th+th, "left", "รายการ", "right", "จำนวน", "right", "จำนวนเงิน")
		b.WriteString(`</tr>`)
		for _, it := range c.Items {
			fmt.Fprintf(&b, `<tr><td style="padding:8px 10px;border-bottom:1px solid #dfe5e0">%s</td><td align="right" style="padding:8px 10px;border-bottom:1px solid #dfe5e0;white-space:nowrap">%s</td><td align="right" style="padding:8px 10px;border-bottom:1px solid #dfe5e0;white-space:nowrap">%s</td></tr>`, esc(it.Name), esc(it.Quantity), esc(it.Amount))
		}
		b.WriteString(`</table>`)
	}
	if c.Reason != "" {
		fmt.Fprintf(&b, `<p style="margin:0 0 18px;padding:12px 14px;background:%s;color:%s"><b>เหตุผล:</b> %s</p>`, c.Tone.Background, c.Tone.Color, strings.ReplaceAll(esc(c.Reason), "\n", "<br>"))
	}
	for _, p := range c.Closing {
		fmt.Fprintf(&b, `<p style="margin:0 0 12px">%s</p>`, esc(p))
	}
	if c.Link != "" {
		fmt.Fprintf(&b, `<table role="presentation" cellpadding="0" cellspacing="0" style="margin:12px 0 16px"><tr><td style="background:#2f6b45"><a href="%s" style="display:inline-block;padding:12px 24px;color:#ffffff;font-weight:bold;text-decoration:none">%s</a></td></tr></table>`, esc(c.Link), esc(c.LinkLabel))
	}
	fmt.Fprintf(&b, `<p style="margin:18px 0 20px">ขอแสดงความนับถือ<br>มะพร้าวหอม อัมพวา</p></td></tr>
<tr><td style="padding:14px 28px;background:#f3f5f3;border-top:1px solid #dfe5e0;font-size:12px;color:#5c6a61">%s</td></tr>
</table></td></tr></table></body></html>`, footer)
	return b.String()
}

func renderText(c Content) string {
	var b strings.Builder
	b.WriteString(c.Title + "\n")
	for _, p := range []string{c.Greeting, c.Intro} {
		if p != "" {
			b.WriteString("\n" + p + "\n")
		}
	}
	if len(c.Rows) > 0 {
		b.WriteString("\n")
		for _, r := range c.Rows {
			fmt.Fprintf(&b, "%s: %s\n", r.Label, r.Value)
		}
	}
	if len(c.Items) > 0 {
		b.WriteString("\n")
		for _, it := range c.Items {
			fmt.Fprintf(&b, "- %s %s %s\n", it.Name, it.Quantity, it.Amount)
		}
	}
	if c.Reason != "" {
		b.WriteString("\nเหตุผล: " + c.Reason + "\n")
	}
	for _, p := range c.Closing {
		b.WriteString("\n" + p + "\n")
	}
	if c.Link != "" {
		fmt.Fprintf(&b, "\n%s: %s\n", c.LinkLabel, c.Link)
	}
	b.WriteString("\nขอแสดงความนับถือ\nมะพร้าวหอม อัมพวา\n\n" + footer + "\n")
	return b.String()
}

// compose is the MIME message of msg to one recipient.
func compose(from, to string, msg Message) *gomail.Message {
	m := gomail.NewMessage()
	m.SetHeader("From", m.FormatAddress(from, "มะพร้าวหอม Backoffice"))
	m.SetHeader("To", to)
	m.SetHeader("Subject", msg.Subject)
	m.SetBody("text/plain", msg.Text)
	m.AddAlternative("text/html", msg.HTML)
	m.Embed(logoCID, gomail.SetCopyFunc(func(w io.Writer) error {
		_, err := w.Write(logo)
		return err
	}))
	return m
}

// Configured reports whether SMTP settings exist.
func Configured() bool {
	return config.Global.Mail.SmtpHost != "" && config.Global.Mail.SmtpUsername != ""
}

// Send emails msg to each address on its own, retrying a failed send up to 3
// times; failed is called for each address given up on.
func Send(to []string, msg Message, failed func(address string, err error)) {
	cfg := config.Global.Mail
	dialer := gomail.NewDialer(cfg.SmtpHost, cfg.SmtpPort, cfg.SmtpUsername, cfg.SmtpPassword)
	for _, address := range to {
		m := compose(cfg.SmtpUsername, address, msg)
		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			if err = dialer.DialAndSend(m); err == nil {
				break
			}
			time.Sleep(time.Duration(attempt) * 3 * time.Second)
		}
		if err != nil {
			failed(address, err)
		}
	}
}
