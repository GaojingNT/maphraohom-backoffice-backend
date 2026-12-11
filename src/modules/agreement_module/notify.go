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

// buildVerifiedMail tells the agent that an admin has checked their
// documents. No ID or bank numbers. Pure, so it is unit-tested.
func buildVerifiedMail(agent models.User, frontendURL string) mailer.Message {
	return mailer.Render(mailer.Content{
		Subject:  "[มะพร้าวหอม] เอกสารของท่านผ่านการตรวจแล้ว",
		Tone:     mailer.ToneSuccess,
		Status:   "ตรวจเอกสารแล้ว",
		Title:    "เอกสารผ่านการตรวจเรียบร้อยแล้ว",
		Greeting: "เรียน คุณ" + agentName(agent),
		Intro:    "ผู้ดูแลตรวจข้อมูลและเอกสารประกอบข้อตกลงการทำงานของท่านเรียบร้อยแล้ว",
		Closing:  []string{"ท่านไม่ต้องดำเนินการใดเพิ่มเติม และใช้งานระบบได้ตามปกติ"},

		LinkLabel: "เข้าใช้งานระบบ",
		Link:      mailer.Link(frontendURL, ""),
	})
}

// buildReopenedMail tells the agent that an admin asked them to fill in the
// agreement again, with the reason when one was given — until they do, the
// app only shows them that form. Pure, so it is unit-tested.
func buildReopenedMail(agent models.User, note, frontendURL string) mailer.Message {
	return mailer.Render(mailer.Content{
		Subject:  "[มะพร้าวหอม] กรุณากรอกข้อมูลข้อตกลงการทำงานใหม่",
		Tone:     mailer.ToneWarning,
		Status:   "ต้องกรอกใหม่",
		Title:    "กรุณากรอกข้อมูลข้อตกลงการทำงานใหม่",
		Greeting: "เรียน คุณ" + agentName(agent),
		Intro:    "ผู้ดูแลตรวจข้อตกลงการทำงานของท่านแล้ว และขอให้ท่านกรอกข้อมูลและยืนยันข้อตกลงอีกครั้ง",
		Reason:   note,
		Closing:  []string{"ท่านจะใช้งานส่วนอื่นของระบบได้อีกครั้งเมื่อกรอกข้อมูลและยืนยันข้อตกลงเรียบร้อยแล้ว"},

		LinkLabel: "กรอกข้อมูลใหม่",
		Link:      mailer.Link(frontendURL, "/agreement"),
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
