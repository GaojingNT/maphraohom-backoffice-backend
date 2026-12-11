package bill_module

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"gopkg.in/gomail.v2"
	"maphraohom.app/maphraohom-backoffice/config"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// approvalMail is the email sent to approvers when an agent submits or
// resubmits a bill.
type approvalMail struct {
	Subject string
	HTML    string
	// Text is the plain-text alternative of HTML. Mail clients show either;
	// a message with only HTML is more likely to be filed as spam.
	Text string
}

// buildApprovalMail renders the notification for a bill waiting for
// approval. resubmitted marks an agent's fix of a bill sent back. Pure, so
// it is unit-tested; every value from the bill is HTML-escaped.
func buildApprovalMail(bill models.Bill, resubmitted bool, frontendURL string) approvalMail {
	agent := "ตัวแทน"
	if bill.Creator != nil {
		if name := strings.TrimSpace(bill.Creator.FirstName + " " + bill.Creator.LastName); name != "" {
			agent = name
		}
	}
	verb := "ส่งบิลใหม่"
	if resubmitted {
		verb = "แก้ไขบิลที่ถูกส่งกลับแล้ว"
	}
	total := bill.Total.StringFixed(2)
	subject := fmt.Sprintf("[มะพร้าวหอม] บิลรออนุมัติ: %s %s ฿%s", agent, verb, total)

	var items, textItems strings.Builder
	for _, item := range bill.Items {
		name := fmt.Sprintf("สินค้า #%d", item.ProductID)
		if item.Product != nil {
			name = item.Product.Name
		}
		fmt.Fprintf(&textItems, "- %s %s %s ฿%s\n", name, item.Quantity.String(), item.Unit, item.Subtotal.StringFixed(2))
		fmt.Fprintf(&items, "<tr><td style=\"padding:4px 8px\">%s</td><td style=\"padding:4px 8px;text-align:right\">%s %s</td><td style=\"padding:4px 8px;text-align:right\">฿%s</td></tr>",
			html.EscapeString(name), item.Quantity.String(), html.EscapeString(item.Unit), item.Subtotal.StringFixed(2))
	}

	// Without the frontend's address a link would be a bare path — broken,
	// and a strong spam signal — so leave it out.
	var linkHTML, linkText string
	if base := strings.TrimRight(strings.TrimSpace(frontendURL), "/"); base != "" {
		link := base + fmt.Sprintf("/bills/%d", bill.ID)
		linkHTML = fmt.Sprintf(`<p><a href="%s">เปิดบิลเพื่ออนุมัติ</a></p>`, html.EscapeString(link))
		linkText = "\nเปิดบิลเพื่ออนุมัติ: " + link + "\n"
	}
	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="th"><head><meta charset="utf-8"><title>%s</title></head>
<body><div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.5">
<p><b>%s</b> %s รอการอนุมัติ</p>
<p>ลูกค้า: %s<br>ที่อยู่: %s<br>ยอดสุทธิ: <b>฿%s</b></p>
<table style="border-collapse:collapse;border:1px solid #ddd">%s</table>
%s</div></body></html>`,
		html.EscapeString(subject),
		html.EscapeString(agent), verb,
		html.EscapeString(bill.CustomerName), html.EscapeString(bill.CustomerAddress), total,
		items.String(), linkHTML)
	text := fmt.Sprintf("%s %s รอการอนุมัติ\n\nลูกค้า: %s\nที่อยู่: %s\nยอดสุทธิ: ฿%s\n\n%s%s",
		agent, verb, bill.CustomerName, bill.CustomerAddress, total, textItems.String(), linkText)

	return approvalMail{Subject: subject, HTML: body, Text: text}
}

// buildDecisionMail renders the email to the agent who issued a bill once
// an admin decides on it: approved (with its new number), returned for
// changes or rejected (with the reason). Pure and unit-tested; every value
// from the bill and the note is HTML-escaped.
func buildDecisionMail(bill models.Bill, decision, note, frontendURL string) approvalMail {
	total := bill.Total.StringFixed(2)
	date := bill.CreatedAt.In(bangkok).Format("02/01/2006 15:04")

	var headline, title, linkLabel, after, accent, bg string
	switch decision {
	case DecisionApprove:
		title = "บิลได้รับการอนุมัติแล้ว"
		headline = "ผู้ดูแลอนุมัติบิลของคุณแล้ว"
		linkLabel = "เปิดบิล"
		after = "พิมพ์หรือแชร์ใบเสร็จได้จากหน้าบิล"
		accent, bg = "#2e7d32", "#eaf6ec"
	case DecisionReject:
		title = "บิลไม่ได้รับการอนุมัติ"
		headline = "ผู้ดูแลไม่อนุมัติบิลของคุณ"
		linkLabel = "เปิดบิล"
		after = "บิลนี้ปิดแล้ว แก้ไขไม่ได้ หากต้องการให้สร้างบิลใหม่"
		accent, bg = "#c62828", "#fdecea"
	default: // DecisionReturn
		title = "บิลถูกส่งกลับให้แก้ไข"
		headline = "ผู้ดูแลส่งบิลของคุณกลับมาให้แก้ไข"
		linkLabel = "เปิดบิลเพื่อแก้ไข"
		after = "แก้ไขตามเหตุผลแล้วกดบันทึก บิลจะถูกส่งให้ผู้ดูแลอนุมัติอีกครั้ง"
		accent, bg = "#e0a100", "#fff6e5"
	}
	subject := fmt.Sprintf("[มะพร้าวหอม] %s: %s ฿%s", title, bill.CustomerName, total)

	number := ""
	if decision == DecisionApprove && bill.BookNo > 0 {
		number = fmt.Sprintf("เล่มที่ %d เลขที่ %d", bill.BookNo, bill.ReceiptNo)
	}
	var numberHTML, numberText string
	if number != "" {
		numberHTML = "<br>" + number
		numberText = "\n" + number
	}
	if decision == DecisionApprove && bill.ShipDate != nil {
		ship := "กำหนดส่ง: " + thaiDay(*bill.ShipDate)
		numberHTML += "<br>" + ship
		numberText += "\n" + ship
	}
	var noteHTML, noteText string
	if strings.TrimSpace(note) != "" {
		noteHTML = fmt.Sprintf(`<p style="padding:8px 12px;background:%s;border-left:3px solid %s">เหตุผล: %s</p>`, bg, accent, html.EscapeString(note))
		noteText = "\nเหตุผล: " + note + "\n"
	}
	var linkHTML, linkText string
	if base := strings.TrimRight(strings.TrimSpace(frontendURL), "/"); base != "" {
		link := base + fmt.Sprintf("/bills/%d", bill.ID)
		linkHTML = fmt.Sprintf(`<p><a href="%s">%s</a></p>`, html.EscapeString(link), linkLabel)
		linkText = "\n" + linkLabel + ": " + link + "\n"
	}

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="th"><head><meta charset="utf-8"><title>%s</title></head>
<body><div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.5">
<p style="color:%s"><b>%s</b></p>
<p>ลูกค้า: %s<br>ยอดสุทธิ: <b>฿%s</b><br>วันที่สร้าง: %s%s</p>
%s<p>%s</p>
%s</div></body></html>`,
		html.EscapeString(subject), accent, headline,
		html.EscapeString(bill.CustomerName), total, date, numberHTML,
		noteHTML, after, linkHTML)
	text := fmt.Sprintf("%s\n\nลูกค้า: %s\nยอดสุทธิ: ฿%s\nวันที่สร้าง: %s%s\n%s\n%s\n%s",
		headline, bill.CustomerName, total, date, numberText, noteText, after, linkText)

	return approvalMail{Subject: subject, HTML: body, Text: text}
}

// bangkok is the shop's time zone, for dates shown in emails.
var bangkok = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Bangkok"); err == nil {
		return loc
	}
	return time.FixedZone("ICT", 7*60*60)
}()

// notifyApprovers emails every approver about a bill waiting for approval,
// in the background — the agent's request never waits for (or fails
// because of) the mail server. Without SMTP settings it only logs.
func (s Service) notifyApprovers(billID int, resubmitted bool) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		repo := s.billRepository()
		bill, err := repo.GetBillByID(ctx, billID, nil, false)
		if err != nil {
			s.log.Error(fmt.Sprintf("[BillApproval] load bill %d for email: %v", billID, err))
			return
		}
		recipients, err := repo.ApproverRecipients(ctx)
		if err != nil {
			s.log.Error(fmt.Sprintf("[BillApproval] load approvers: %v", err))
			return
		}
		s.sendMail(billID, recipients, buildApprovalMail(bill, resubmitted, config.Global.App.AppFrontendUrl))
	}()
}

// notifyCreatorOfDecision emails the agent who issued a bill the admin's
// decision on it (approved / returned / rejected, with the reason).
// Background, like notifyApprovers.
func (s Service) notifyCreatorOfDecision(billID int, decision, note string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		repo := s.billRepository()
		bill, err := repo.GetBillByID(ctx, billID, nil, false)
		if err != nil {
			s.log.Error(fmt.Sprintf("[BillApproval] load bill %d for email: %v", billID, err))
			return
		}
		recipient, err := repo.CreatorRecipient(ctx, billID)
		if err != nil {
			s.log.Error(fmt.Sprintf("[BillApproval] load creator of bill %d: %v", billID, err))
			return
		}
		if recipient == nil {
			return
		}
		s.sendMail(billID, []approverRecipient{*recipient}, buildDecisionMail(bill, decision, note, config.Global.App.AppFrontendUrl))
	}()
}

// sendMail sends msg to each recipient (text + HTML), retrying a failed send
// up to 3 times. Without SMTP settings it only logs.
func (s Service) sendMail(billID int, recipients []approverRecipient, msg approvalMail) {
	if len(recipients) == 0 {
		return
	}
	mailCfg := config.Global.Mail
	if mailCfg.SmtpHost == "" || mailCfg.SmtpUsername == "" {
		s.log.Info(fmt.Sprintf("[BillApproval] SMTP not configured — would email %d recipient(s): %s", len(recipients), msg.Subject))
		return
	}

	dialer := gomail.NewDialer(mailCfg.SmtpHost, mailCfg.SmtpPort, mailCfg.SmtpUsername, mailCfg.SmtpPassword)
	for _, rcpt := range recipients {
		m := gomail.NewMessage()
		m.SetHeader("From", m.FormatAddress(mailCfg.SmtpUsername, "มะพร้าวหอม Backoffice"))
		m.SetHeader("To", rcpt.Email)
		m.SetHeader("Subject", msg.Subject)
		m.SetBody("text/plain", msg.Text)
		m.AddAlternative("text/html", msg.HTML)

		var sendErr error
		for attempt := 1; attempt <= 3; attempt++ {
			if sendErr = dialer.DialAndSend(m); sendErr == nil {
				break
			}
			time.Sleep(time.Duration(attempt) * 3 * time.Second)
		}
		if sendErr != nil {
			s.log.Error(fmt.Sprintf("[BillApproval] email bill %d to %s: %v", billID, rcpt.Email, sendErr))
		}
	}
}
