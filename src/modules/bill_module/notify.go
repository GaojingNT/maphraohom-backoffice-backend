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

	var items strings.Builder
	for _, item := range bill.Items {
		name := fmt.Sprintf("สินค้า #%d", item.ProductID)
		if item.Product != nil {
			name = item.Product.Name
		}
		fmt.Fprintf(&items, "<tr><td style=\"padding:4px 8px\">%s</td><td style=\"padding:4px 8px;text-align:right\">%s %s</td><td style=\"padding:4px 8px;text-align:right\">฿%s</td></tr>",
			html.EscapeString(name), item.Quantity.String(), html.EscapeString(item.Unit), item.Subtotal.StringFixed(2))
	}

	link := strings.TrimRight(frontendURL, "/") + fmt.Sprintf("/bills/%d", bill.ID)
	body := fmt.Sprintf(`<div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.5">
<p><b>%s</b> %s รอการอนุมัติ</p>
<p>ลูกค้า: %s<br>ที่อยู่: %s<br>ยอดสุทธิ: <b>฿%s</b></p>
<table style="border-collapse:collapse;border:1px solid #ddd">%s</table>
<p><a href="%s">เปิดบิลเพื่ออนุมัติ</a></p>
</div>`,
		html.EscapeString(agent), verb,
		html.EscapeString(bill.CustomerName), html.EscapeString(bill.CustomerAddress), total,
		items.String(), html.EscapeString(link))

	return approvalMail{Subject: subject, HTML: body}
}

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
		if len(recipients) == 0 {
			return
		}

		mailCfg := config.Global.Mail
		msg := buildApprovalMail(bill, resubmitted, config.Global.App.AppFrontendUrl)
		if mailCfg.SmtpHost == "" || mailCfg.SmtpUsername == "" {
			s.log.Info(fmt.Sprintf("[BillApproval] SMTP not configured — would email %d approver(s): %s", len(recipients), msg.Subject))
			return
		}

		dialer := gomail.NewDialer(mailCfg.SmtpHost, mailCfg.SmtpPort, mailCfg.SmtpUsername, mailCfg.SmtpPassword)
		for _, rcpt := range recipients {
			m := gomail.NewMessage()
			m.SetHeader("From", m.FormatAddress(mailCfg.SmtpUsername, "มะพร้าวหอม Backoffice"))
			m.SetHeader("To", rcpt.Email)
			m.SetHeader("Subject", msg.Subject)
			m.SetBody("text/html", msg.HTML)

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
	}()
}
