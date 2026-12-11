package agreement_module

import (
	"fmt"

	"maphraohom.app/maphraohom-backoffice/src/mailer"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// agentName is the agent's full name, or their email without one.
func agentName(agent models.User) string {
	if name := collapse(agent.FirstName + " " + agent.LastName); name != "" {
		return name
	}
	return agent.Email
}

// buildSignedMail tells an admin that an agent signed the agreement. It
// carries no personal details (no ID or bank numbers) — only the name and
// a link to the agent's page. Pure, so it is unit-tested.
func buildSignedMail(agent models.User, frontendURL string) mailer.Message {
	name := agentName(agent)
	return mailer.Render(mailer.Content{
		Subject:  fmt.Sprintf("[มะพร้าวหอม] ตัวแทน %s ยืนยันข้อตกลงการทำงานแล้ว", name),
		Tone:     mailer.ToneSuccess,
		Status:   "ยืนยันแล้ว",
		Title:    "ตัวแทนยืนยันข้อตกลงการทำงานแล้ว",
		Greeting: "เรียน ผู้ดูแลระบบ",
		Intro:    "ตัวแทนกรอกข้อมูลและยืนยันข้อตกลงการทำงานออนไลน์เรียบร้อยแล้ว โดยมีรายละเอียดดังนี้",
		Rows: []mailer.Row{
			{Label: "ตัวแทน", Value: name},
			{Label: "ข้อตกลง", Value: "ฉบับ " + models.AgreementVersion},
		},
		Closing:   []string{"กรุณาตรวจเอกสาร (สมุดบัญชี บัตรประชาชน) ก่อนโอนเงินเดือนครั้งแรก"},
		LinkLabel: "เปิดหน้าตัวแทน",
		Link:      mailer.Link(frontendURL, fmt.Sprintf("/admin/agents/%d", agent.ID)),
	})
}

// buildWelcomeMail is the email to the agent who just signed, with a link
// to the app. It is also the first mail they get from us: the "done"
// screen tells them to look for it and mark it "not spam", so that later
// bill decisions reach their inbox. Like buildSignedMail it carries no ID
// or bank numbers. Pure, so it is unit-tested.
func buildWelcomeMail(agent models.User, frontendURL string) mailer.Message {
	return mailer.Render(mailer.Content{
		Subject:  "[มะพร้าวหอม] ยืนยันข้อตกลงเรียบร้อย เริ่มใช้งานระบบได้เลย",
		Tone:     mailer.ToneSuccess,
		Status:   "ยืนยันแล้ว",
		Title:    "ยินดีต้อนรับสู่มะพร้าวหอม",
		Greeting: "เรียน คุณ" + agentName(agent),
		Intro:    fmt.Sprintf("ระบบได้รับข้อตกลงการทำงานออนไลน์ (ฉบับ %s) ของท่านแล้ว ท่านเริ่มใช้งานระบบได้ทันที", models.AgreementVersion),
		Closing: []string{
			"เมื่อผู้ดูแลอนุมัติ ส่งกลับให้แก้ไข หรือไม่อนุมัติบิลของท่าน ระบบจะแจ้งมาที่อีเมลนี้",
			"หากพบอีเมลนี้ในจดหมายขยะ กรุณากด \"รายงานว่าไม่ใช่จดหมายขยะ\" เพื่อให้ได้รับการแจ้งเตือนครั้งต่อไป",
		},
		LinkLabel: "เข้าใช้งานระบบ",
		Link:      mailer.Link(frontendURL, ""),
	})
}

// sendMail sends msg to each recipient. Without SMTP settings it only logs.
func (s Service) sendMail(agentID int, recipients []models.User, msg mailer.Message) {
	if len(recipients) == 0 {
		return
	}
	if !mailer.Configured() {
		s.log.Info(fmt.Sprintf("[Agreement] SMTP not configured — would email %d recipient(s): %s", len(recipients), msg.Subject))
		return
	}
	to := make([]string, 0, len(recipients))
	for _, r := range recipients {
		to = append(to, r.Email)
	}
	mailer.Send(to, msg, func(address string, err error) {
		s.log.Error(fmt.Sprintf("[Agreement] email about agent %d to %s: %v", agentID, address, err))
	})
}
