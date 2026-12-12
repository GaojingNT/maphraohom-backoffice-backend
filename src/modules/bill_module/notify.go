package bill_module

import (
	"context"
	"fmt"
	"strings"
	"time"

	"maphraohom.app/maphraohom-backoffice/config"
	"maphraohom.app/maphraohom-backoffice/src/mailer"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// personName is a user's full name, or fallback when they have none.
func personName(u *models.User, fallback string) string {
	if u != nil {
		if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
			return name
		}
	}
	return fallback
}

// billLink is a bill's page ("" without the frontend's address).
func billLink(frontendURL string, billID int) string {
	return mailer.Link(frontendURL, fmt.Sprintf("/bills/%d", billID))
}

// buildApprovalMail renders the notification for a bill waiting for
// approval. resubmitted marks an agent's fix of a bill sent back. Pure, so
// it is unit-tested.
func buildApprovalMail(bill models.Bill, resubmitted bool, frontendURL string) mailer.Message {
	agent := personName(bill.Creator, "ตัวแทน")
	verb := "ส่งบิลใหม่"
	if resubmitted {
		verb = "แก้ไขบิลที่ถูกส่งกลับแล้ว"
	}
	total := mailer.Baht(bill.Total)
	items := make([]mailer.Item, 0, len(bill.Items))
	for _, item := range bill.Items {
		name := fmt.Sprintf("สินค้า #%d", item.ProductID)
		if item.Product != nil {
			name = item.Product.Name
		}
		items = append(items, mailer.Item{Name: name, Quantity: item.Quantity.String() + " " + item.Unit, Amount: mailer.Baht(item.Subtotal)})
	}
	return mailer.Render(mailer.Content{
		Subject:  fmt.Sprintf("[มะพร้าวหอม] บิลรออนุมัติ: %s %s %s", agent, verb, total),
		Tone:     mailer.ToneWarning,
		Status:   "รออนุมัติ",
		Title:    "บิลรอการอนุมัติ",
		Greeting: "เรียน ผู้ดูแลระบบ",
		Intro:    fmt.Sprintf("%s %s และรอการอนุมัติจากท่าน โดยมีรายละเอียดดังนี้", agent, verb),
		Rows: nonEmptyRows([]mailer.Row{
			{Label: "ลูกค้า", Value: bill.CustomerName},
			{Label: "ในนาม", Value: bill.CustomerCompanyName},
			{Label: "ที่อยู่", Value: bill.CustomerAddress},
			{Label: "ส่งที่", Value: bill.ShipAddress},
			{Label: "ยอดสุทธิ", Value: total},
		}),
		Items:     items,
		LinkLabel: "เปิดบิลเพื่ออนุมัติ",
		Link:      billLink(frontendURL, bill.ID),
	})
}

// buildDecisionMail renders the email to the agent who issued a bill once
// an admin decides on it: approved (with its new number and ship date),
// returned for changes or rejected (with the reason). Pure and unit-tested.
func buildDecisionMail(bill models.Bill, decision, note, frontendURL string) mailer.Message {
	total := mailer.Baht(bill.Total)
	c := mailer.Content{
		Greeting:  "เรียน คุณ" + personName(bill.Creator, "ตัวแทน"),
		LinkLabel: "เปิดบิล",
		Link:      billLink(frontendURL, bill.ID),
		Reason:    strings.TrimSpace(note),
	}
	switch decision {
	case DecisionApprove:
		c.Tone, c.Status = mailer.ToneSuccess, "อนุมัติแล้ว"
		c.Title = "บิลได้รับการอนุมัติแล้ว"
		c.Intro = "ผู้ดูแลอนุมัติบิลของท่านแล้ว โดยมีรายละเอียดดังนี้"
		c.Closing = []string{"ท่านสามารถพิมพ์หรือแชร์ใบเสร็จได้จากหน้าบิล"}
		if bill.BookNo > 0 {
			c.Rows = append(c.Rows, mailer.Row{Label: "เลขที่บิล", Value: fmt.Sprintf("เล่มที่ %d เลขที่ %d", bill.BookNo, bill.ReceiptNo)})
		}
	case DecisionReject:
		c.Tone, c.Status = mailer.ToneDanger, "ไม่อนุมัติ"
		c.Title = "บิลไม่ได้รับการอนุมัติ"
		c.Intro = "ผู้ดูแลไม่อนุมัติบิลของท่าน โดยมีรายละเอียดดังนี้"
		c.Closing = []string{"บิลนี้ปิดแล้ว แก้ไขไม่ได้ หากต้องการดำเนินการต่อ กรุณาสร้างบิลใหม่"}
	default: // DecisionReturn
		c.Tone, c.Status = mailer.ToneWarning, "ส่งกลับให้แก้ไข"
		c.Title = "บิลถูกส่งกลับให้แก้ไข"
		c.Intro = "ผู้ดูแลส่งบิลของท่านกลับมาให้แก้ไข โดยมีรายละเอียดดังนี้"
		c.LinkLabel = "เปิดบิลเพื่อแก้ไข"
		c.Closing = []string{"กรุณาแก้ไขตามเหตุผลแล้วกดบันทึก บิลจะถูกส่งให้ผู้ดูแลอนุมัติอีกครั้ง"}
	}
	c.Subject = fmt.Sprintf("[มะพร้าวหอม] %s: %s %s", c.Title, bill.CustomerName, total)
	c.Rows = append(c.Rows,
		mailer.Row{Label: "ลูกค้า", Value: bill.CustomerName},
		mailer.Row{Label: "ยอดสุทธิ", Value: total},
		mailer.Row{Label: "วันที่สร้าง", Value: bill.CreatedAt.In(bangkok).Format("02/01/2006 15:04") + " น."},
	)
	if decision == DecisionApprove && bill.ShipDate != nil {
		c.Rows = append(c.Rows, mailer.Row{Label: "กำหนดส่ง", Value: thaiDay(*bill.ShipDate)})
	}
	return mailer.Render(c)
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

// sendMail sends msg to each recipient. Without SMTP settings it only logs.
func (s Service) sendMail(billID int, recipients []approverRecipient, msg mailer.Message) {
	if len(recipients) == 0 {
		return
	}
	if !mailer.Configured() {
		s.log.Info(fmt.Sprintf("[BillApproval] SMTP not configured — would email %d recipient(s): %s", len(recipients), msg.Subject))
		return
	}
	to := make([]string, 0, len(recipients))
	for _, r := range recipients {
		to = append(to, r.Email)
	}
	mailer.Send(to, msg, func(address string, err error) {
		s.log.Error(fmt.Sprintf("[BillApproval] email bill %d to %s: %v", billID, address, err))
	})
}

// nonEmptyRows drops rows with nothing to show.
func nonEmptyRows(rows []mailer.Row) []mailer.Row {
	out := rows[:0]
	for _, r := range rows {
		if strings.TrimSpace(r.Value) != "" {
			out = append(out, r)
		}
	}
	return out
}
