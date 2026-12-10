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

// sendMail sends msg to each recipient, retrying a failed send up to 3
// times. Without SMTP settings it only logs.
func (s Service) sendMail(agentID int, recipients []models.User, msg signedMail) {
	if len(recipients) == 0 {
		return
	}
	mailCfg := config.Global.Mail
	if mailCfg.SmtpHost == "" || mailCfg.SmtpUsername == "" {
		s.log.Info(fmt.Sprintf("[Agreement] SMTP not configured — would email %d admin(s): %s", len(recipients), msg.Subject))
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
