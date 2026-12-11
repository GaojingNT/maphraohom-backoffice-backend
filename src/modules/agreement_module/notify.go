package agreement_module

import (
	"fmt"
	"html"
	"strings"
	"time"

	"gopkg.in/gomail.v2"
	"maphraohom.app/maphraohom-backoffice/config"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

type signedMail struct {
	Subject string
	HTML    string
	Text    string
}

// buildSignedMail tells an admin that an agent signed the agreement. It
// carries no personal details (no ID or bank numbers) — only the name and
// a link to the agent's page. Pure, so it is unit-tested.
func buildSignedMail(agent models.User, frontendURL string) signedMail {
	name := collapse(agent.FirstName + " " + agent.LastName)
	if name == "" {
		name = agent.Email
	}
	link := strings.TrimRight(frontendURL, "/") + fmt.Sprintf("/admin/agents/%d", agent.ID)
	subject := fmt.Sprintf("ตัวแทน %s ยืนยันข้อตกลงการทำงานแล้ว", name)
	text := fmt.Sprintf("ตัวแทน %s กรอกข้อมูลและยืนยันข้อตกลงการทำงานออนไลน์ (ฉบับ %s) แล้ว\nกรุณาตรวจเอกสาร (สมุดบัญชี บัตรประชาชน) ก่อนโอนเงินเดือนครั้งแรก:\n%s\n",
		name, models.AgreementVersion, link)
	htmlBody := fmt.Sprintf(`<p>ตัวแทน <b>%s</b> กรอกข้อมูลและยืนยันข้อตกลงการทำงานออนไลน์ (ฉบับ %s) แล้ว</p>
<p>กรุณาตรวจเอกสาร (สมุดบัญชี บัตรประชาชน) ก่อนโอนเงินเดือนครั้งแรก</p>
<p><a href="%s">เปิดหน้าตัวแทน</a></p>`, html.EscapeString(name), models.AgreementVersion, html.EscapeString(link))
	return signedMail{Subject: subject, HTML: htmlBody, Text: text}
}

// buildWelcomeMail is the email to the agent who just signed, with a link
// to the app. It is also the first mail they get from us: the "done"
// screen tells them to look for it and mark it "not spam", so that later
// bill decisions reach their inbox. Like buildSignedMail it carries no ID
// or bank numbers. Pure, so it is unit-tested.
func buildWelcomeMail(agent models.User, frontendURL string) signedMail {
	name := collapse(agent.FirstName + " " + agent.LastName)
	if name == "" {
		name = agent.Email
	}
	subject := "[มะพร้าวหอม] ยืนยันข้อตกลงเรียบร้อย เริ่มใช้งานระบบได้เลย"
	// Without the frontend's address a link would be a bare path — broken,
	// and a strong spam signal — so leave it out.
	var linkHTML, linkText string
	if base := strings.TrimRight(strings.TrimSpace(frontendURL), "/"); base != "" {
		linkHTML = fmt.Sprintf(`<p><a href="%s">เข้าใช้งานระบบ</a></p>`, html.EscapeString(base))
		linkText = "\nเข้าใช้งานระบบ: " + base + "\n"
	}
	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="th"><head><meta charset="utf-8"><title>%s</title></head>
<body><div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.5">
<p>สวัสดีคุณ <b>%s</b></p>
<p>ระบบได้รับข้อตกลงการทำงานออนไลน์ (ฉบับ %s) ของคุณแล้ว เริ่มใช้งานระบบได้เลย</p>
%s<p>เมื่อผู้ดูแลอนุมัติ ส่งกลับให้แก้ไข หรือไม่อนุมัติบิลของคุณ ระบบจะแจ้งมาที่อีเมลนี้</p>
<p>หากพบอีเมลนี้ในจดหมายขยะ กรุณากด "รายงานว่าไม่ใช่จดหมายขยะ" เพื่อให้ได้รับการแจ้งเตือนครั้งต่อไป</p>
</div></body></html>`,
		html.EscapeString(subject), html.EscapeString(name), models.AgreementVersion, linkHTML)
	text := fmt.Sprintf("สวัสดีคุณ %s\n\nระบบได้รับข้อตกลงการทำงานออนไลน์ (ฉบับ %s) ของคุณแล้ว เริ่มใช้งานระบบได้เลย\n%s\nเมื่อผู้ดูแลอนุมัติ ส่งกลับให้แก้ไข หรือไม่อนุมัติบิลของคุณ ระบบจะแจ้งมาที่อีเมลนี้\n\nหากพบอีเมลนี้ในจดหมายขยะ กรุณากด \"รายงานว่าไม่ใช่จดหมายขยะ\" เพื่อให้ได้รับการแจ้งเตือนครั้งต่อไป\n",
		name, models.AgreementVersion, linkText)
	return signedMail{Subject: subject, HTML: body, Text: text}
}

// sendMail sends msg to each recipient, retrying a failed send up to 3
// times. Without SMTP settings it only logs.
func (s Service) sendMail(agentID int, recipients []models.User, msg signedMail) {
	if len(recipients) == 0 {
		return
	}
	mailCfg := config.Global.Mail
	if mailCfg.SmtpHost == "" || mailCfg.SmtpUsername == "" {
		s.log.Info(fmt.Sprintf("[Agreement] SMTP not configured — would email %d recipient(s): %s", len(recipients), msg.Subject))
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
			s.log.Error(fmt.Sprintf("[Agreement] email about agent %d to %s: %v", agentID, rcpt.Email, sendErr))
		}
	}
}
