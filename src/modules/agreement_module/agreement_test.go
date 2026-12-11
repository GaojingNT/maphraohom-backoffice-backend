package agreement_module

import (
	"strings"
	"testing"
	"time"

	"maphraohom.app/maphraohom-backoffice/src/models"
)

var testNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// validSubmit is a complete, valid submission for user 7.
func validSubmit() SubmitAgreement {
	return SubmitAgreement{
		AgreementData: AgreementData{
			FirstName: "สมหญิง", LastName: "ตัวอย่าง", Nickname: "หญิง",
			BirthDate: "1995-03-12", NationalID: "1-1015-00000-00-8",
			Phone: "081-234-5678", LineID: "ying", Address: "99/1 อัมพวา",
			EmergencyName: "สมศักดิ์", EmergencyRelation: "พ่อ", EmergencyPhone: "0898765432",
			BankName: "กสิกรไทย", BankBranch: "อัมพวา", BankAccountNo: "123-4-56789-0", BankAccountName: "น.ส. สมหญิง ตัวอย่าง",
			BankBookImage: "agreements/7/bank_book-a.jpeg", IDCardImage: "agreements/7/id_card-b.png",
		},
		AcceptTerms: true, AcceptPdpa: true, CertifyBank: true,
		SignedName: "  สมหญิง   ตัวอย่าง ",
	}
}

func failedFields(dto SubmitAgreement) map[string]string {
	normalize(&dto.AgreementData)
	out := map[string]string{}
	for _, e := range validateSubmit(dto, 7, testNow) {
		out[e.FailedField] = e.Tag
	}
	return out
}

func TestValidateSubmitAcceptsValid(t *testing.T) {
	if got := failedFields(validSubmit()); len(got) != 0 {
		t.Fatalf("valid submission rejected: %v", got)
	}
}

func TestNormalizeKeepsDigits(t *testing.T) {
	dto := validSubmit()
	normalize(&dto.AgreementData)
	if dto.BankAccountNo != "1234567890" {
		t.Errorf("account = %q", dto.BankAccountNo)
	}
	if dto.NationalID != "1101500000008" {
		t.Errorf("national id = %q", dto.NationalID)
	}
}

func TestValidateSubmitRejects(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(*SubmitAgreement)
		field string
		tag   string
	}{
		{"missing first name", func(d *SubmitAgreement) { d.FirstName = " " }, "firstName", "required"},
		{"bad national id", func(d *SubmitAgreement) { d.NationalID = "1234567890123" }, "nationalId", "thai_national_id"},
		{"bad birth date", func(d *SubmitAgreement) { d.BirthDate = "12/03/2538" }, "birthDate", "date"},
		{"too young", func(d *SubmitAgreement) { d.BirthDate = "2015-01-01" }, "birthDate", "range"},
		{"short phone", func(d *SubmitAgreement) { d.Phone = "0812" }, "phone", "phone"},
		{"no emergency phone", func(d *SubmitAgreement) { d.EmergencyPhone = "" }, "emergencyPhone", "required"},
		{"short account", func(d *SubmitAgreement) { d.BankAccountNo = "12345" }, "bankAccountNo", "bank_account"},
		{"someone else's file", func(d *SubmitAgreement) { d.IDCardImage = "agreements/8/id_card-x.png" }, "idCardImage", "agreement_file"},
		{"prefix trick", func(d *SubmitAgreement) { d.IDCardImage = "agreements/70/id_card-x.png" }, "idCardImage", "agreement_file"},
		{"traversal", func(d *SubmitAgreement) { d.BankBookImage = "agreements/7/../8/x.png" }, "bankBookImage", "agreement_file"},
		{"public file", func(d *SubmitAgreement) { d.BankBookImage = "bills/slips/x.png" }, "bankBookImage", "agreement_file"},
		{"no bank certify", func(d *SubmitAgreement) { d.CertifyBank = false }, "certifyBank", "accepted"},
		{"no terms", func(d *SubmitAgreement) { d.AcceptTerms = false }, "acceptTerms", "accepted"},
		{"no pdpa", func(d *SubmitAgreement) { d.AcceptPdpa = false }, "acceptPdpa", "accepted"},
		{"signature differs", func(d *SubmitAgreement) { d.SignedName = "สมหญิง" }, "signedName", "matches_name"},
		{"no signature", func(d *SubmitAgreement) { d.SignedName = "" }, "signedName", "required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dto := validSubmit()
			tc.edit(&dto)
			got := failedFields(dto)
			if got[tc.field] != tc.tag {
				t.Fatalf("want %s=%s, got %v", tc.field, tc.tag, got)
			}
		})
	}
}

func TestMaskAccount(t *testing.T) {
	if got := maskAccount("1234567890"); got != "xxxxxx7890" {
		t.Errorf("maskAccount = %q", got)
	}
	if got := maskAccount(""); got != "" {
		t.Errorf("maskAccount empty = %q", got)
	}
}

func TestDataResponseMasksForOwnerView(t *testing.T) {
	d := validSubmit().AgreementData
	normalize(&d)
	masked := dataResponse(d, true)
	if strings.Contains(masked.BankAccountNo, "123456") || masked.NationalID == d.NationalID {
		t.Errorf("not masked: %q %q", masked.BankAccountNo, masked.NationalID)
	}
	full := dataResponse(d, false)
	if full.BankAccountNo != "1234567890" || full.IDCardImageURL != "/api/v1/agreement-files/agreements/7/id_card-b.png" {
		t.Errorf("full = %+v", full)
	}
}

func TestAgreementStatusOf(t *testing.T) {
	row := func(status, version string) models.AgentAgreement {
		return models.AgentAgreement{Status: status, Version: version}
	}
	cases := []struct {
		rows []models.AgentAgreement
		want string
	}{
		{nil, models.AgreementNone},
		{[]models.AgentAgreement{row(models.AgreementSigned, models.AgreementVersion)}, models.AgreementSigned},
		{[]models.AgentAgreement{row(models.AgreementVerified, models.AgreementVersion)}, models.AgreementVerified},
		{[]models.AgentAgreement{row(models.AgreementReopened, models.AgreementVersion), row(models.AgreementVerified, models.AgreementVersion)}, models.AgreementReopened},
		{[]models.AgentAgreement{row(models.AgreementVerified, "v0")}, models.AgreementOutdated},
	}
	for _, tc := range cases {
		if got := models.AgreementStatusOf(tc.rows); got != tc.want {
			t.Errorf("AgreementStatusOf(%v) = %s, want %s", tc.rows, got, tc.want)
		}
	}
}

func TestAgreementRequiredOnlyForAgents(t *testing.T) {
	// No DB needed: admins and a disabled gate short-circuit.
	if req, err := models.AgreementRequired(nil, 1, models.RoleAdmin); err != nil || req {
		t.Fatalf("admin required=%v err=%v", req, err)
	}
	t.Setenv("AGENT_AGREEMENT_REQUIRED", "false")
	if req, err := models.AgreementRequired(nil, 1, models.RoleAgent); err != nil || req {
		t.Fatalf("gate off: required=%v err=%v", req, err)
	}
}

func TestBuildSignedMailHasNoPersonalNumbers(t *testing.T) {
	agent := models.User{BaseModel: models.BaseModel{ID: 12}, FirstName: "สมหญิง", LastName: "<b>x</b>", NationalID: "1101500000008", BankAccountNo: "1234567890"}
	m := buildSignedMail(agent, "https://bill.example/")
	for _, body := range []string{m.Text, m.HTML, m.Subject} {
		if strings.Contains(body, "1101500000008") || strings.Contains(body, "1234567890") {
			t.Fatalf("mail leaks a personal number: %s", body)
		}
	}
	if !strings.Contains(m.Text, "https://bill.example/admin/agents/12") {
		t.Errorf("link missing: %s", m.Text)
	}
	if strings.Contains(m.HTML, "<b>x</b>") {
		t.Errorf("name not escaped: %s", m.HTML)
	}
}

func TestBuildWelcomeMail(t *testing.T) {
	agent := models.User{BaseModel: models.BaseModel{ID: 12}, FirstName: "สมหญิง", LastName: "<b>x</b>", NationalID: "1101500000008", BankAccountNo: "1234567890"}
	m := buildWelcomeMail(agent, "https://bill.example/")
	for _, body := range []string{m.Text, m.HTML, m.Subject} {
		if strings.Contains(body, "1101500000008") || strings.Contains(body, "1234567890") {
			t.Fatalf("mail leaks a personal number: %s", body)
		}
		if strings.Contains(body, "%!") {
			t.Fatalf("bad format verb: %s", body)
		}
	}
	if !strings.Contains(m.Text, "https://bill.example\n") || !strings.Contains(m.HTML, `href="https://bill.example"`) {
		t.Errorf("app link missing: %s", m.Text)
	}
	if strings.Contains(m.HTML, "<b>x</b>") {
		t.Errorf("name not escaped: %s", m.HTML)
	}
	if noLink := buildWelcomeMail(agent, " "); strings.Contains(noLink.HTML, "href") || strings.Contains(noLink.Text, "เข้าใช้งานระบบ:") {
		t.Errorf("link without a frontend address: %s", noLink.HTML)
	}
}

func TestBuildReviewMails(t *testing.T) {
	agent := models.User{BaseModel: models.BaseModel{ID: 12}, FirstName: "สมหญิง", LastName: "<b>x</b>", NationalID: "1101500000008", BankAccountNo: "1234567890"}
	verified := buildVerifiedMail(agent, "https://bill.example/")
	reopened := buildReopenedMail(agent, "รูปบัตร <ไม่ชัด>", "https://bill.example/")
	for _, body := range []string{verified.Text, verified.HTML, reopened.Text, reopened.HTML} {
		if strings.Contains(body, "1101500000008") || strings.Contains(body, "1234567890") || strings.Contains(body, "<b>x</b></p>") {
			t.Fatalf("mail leaks a personal number or is not escaped: %s", body)
		}
	}
	if !strings.Contains(verified.HTML, `href="https://bill.example"`) || strings.Contains(verified.Text, "เหตุผล") {
		t.Errorf("verified mail = %s", verified.Text)
	}
	if !strings.Contains(reopened.HTML, `href="https://bill.example/agreement"`) || !strings.Contains(reopened.Text, "เหตุผล: รูปบัตร <ไม่ชัด>") || !strings.Contains(reopened.HTML, "&lt;ไม่ชัด&gt;") {
		t.Errorf("reopened mail = %s", reopened.Text)
	}
	if noReason := buildReopenedMail(agent, "", ""); strings.Contains(noReason.Text, "เหตุผล") || strings.Contains(noReason.HTML, "href") {
		t.Errorf("no note and no address: %s", noReason.Text)
	}
}
