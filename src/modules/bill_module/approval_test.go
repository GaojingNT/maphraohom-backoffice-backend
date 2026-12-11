package bill_module

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func TestDecisionAllowedFrom(t *testing.T) {
	cases := []struct {
		decision, status string
		want             bool
	}{
		{DecisionApprove, models.BillApprovalPending, true},
		{DecisionApprove, models.BillApprovalReturned, true},
		{DecisionApprove, models.BillApprovalApproved, false},
		{DecisionApprove, models.BillApprovalRejected, false},
		{DecisionReturn, models.BillApprovalPending, true},
		{DecisionReturn, models.BillApprovalReturned, false},
		{DecisionReturn, models.BillApprovalApproved, false},
		{DecisionReject, models.BillApprovalPending, true},
		{DecisionReject, models.BillApprovalReturned, true},
		{DecisionReject, models.BillApprovalRejected, false},
		{"bogus", models.BillApprovalPending, false},
	}
	for _, c := range cases {
		if got := decisionAllowedFrom(c.decision, c.status); got != c.want {
			t.Errorf("decisionAllowedFrom(%s, %s) = %v, want %v", c.decision, c.status, got, c.want)
		}
	}
}

func TestValidateDecisionNote(t *testing.T) {
	if _, errs := validateDecisionNote(DecisionApprove, "  "); len(errs) != 0 {
		t.Errorf("approve without note: %v", errs)
	}
	for _, d := range []string{DecisionReturn, DecisionReject} {
		if _, errs := validateDecisionNote(d, "   "); len(errs) != 1 || errs[0].Tag != "required" {
			t.Errorf("%s without note: %v", d, errs)
		}
	}
	if note, errs := validateDecisionNote(DecisionReturn, "  ราคาผิด  "); len(errs) != 0 || note != "ราคาผิด" {
		t.Errorf("trimmed note = %q, %v", note, errs)
	}
	if _, errs := validateDecisionNote(DecisionReject, strings.Repeat("ก", 501)); len(errs) != 1 || errs[0].Tag != "max=500" {
		t.Errorf("501 runes: %v", errs)
	}
	if _, errs := validateDecisionNote(DecisionReject, strings.Repeat("ก", 500)); len(errs) != 0 {
		t.Errorf("500 runes: %v", errs)
	}
}

func TestBillApprovalAgentEditable(t *testing.T) {
	for status, want := range map[string]bool{
		models.BillApprovalPending:  true,
		models.BillApprovalReturned: true,
		models.BillApprovalApproved: false,
		models.BillApprovalRejected: false,
	} {
		if got := models.BillApprovalAgentEditable(status); got != want {
			t.Errorf("%s: %v, want %v", status, got, want)
		}
	}
}

func TestBuildApprovalMail(t *testing.T) {
	bill := models.Bill{
		CustomerName:    "<script>x</script>",
		CustomerAddress: "อัมพวา",
		Total:           decimal.RequireFromString("1260"),
		Creator:         &models.User{FirstName: "สมชาย", LastName: "ใจดี"},
		Items: []models.BillItem{{
			ProductID: 3, Product: &models.Product{Name: "เนื้อพับ"}, Unit: "กก.",
			Quantity: decimal.RequireFromString("7.5"), Subtotal: decimal.RequireFromString("900"),
		}},
	}
	bill.ID = 42

	m := buildApprovalMail(bill, false, "https://app.example.test/")
	if !strings.Contains(m.Subject, "สมชาย ใจดี") || !strings.Contains(m.Subject, "฿1,260.00") || !strings.Contains(m.Subject, "บิลใหม่") {
		t.Errorf("subject = %q", m.Subject)
	}
	if strings.Contains(m.HTML, "<script>") || !strings.Contains(m.HTML, "&lt;script&gt;") {
		t.Error("customer name not escaped")
	}
	if !strings.Contains(m.HTML, `href="https://app.example.test/bills/42"`) {
		t.Errorf("missing link: %s", m.HTML)
	}
	if !strings.Contains(m.HTML, "เนื้อพับ") || !strings.Contains(m.HTML, "7.5 กก.") {
		t.Error("missing item")
	}

	if !strings.Contains(m.Text, "https://app.example.test/bills/42") || !strings.Contains(m.Text, "เนื้อพับ") || strings.Contains(m.Text, "<tr>") {
		t.Errorf("text part = %q", m.Text)
	}
	if n := buildApprovalMail(bill, false, ""); strings.Contains(n.HTML, "href=") || strings.Contains(n.Text, "/bills/") {
		t.Errorf("no frontend URL must mean no link: %s", n.HTML)
	}
	r := buildApprovalMail(bill, true, "https://app.example.test")
	if !strings.Contains(r.Subject, "แก้ไขบิลที่ถูกส่งกลับ") {
		t.Errorf("resubmitted subject = %q", r.Subject)
	}
}

func TestBuildDecisionMail(t *testing.T) {
	bill := models.Bill{
		CustomerName: "ร้าน <b>ป้า</b>",
		Total:        decimal.RequireFromString("900"),
	}
	bill.ID = 7
	bill.CreatedAt = time.Date(2026, 12, 9, 15, 51, 0, 0, time.UTC)

	m := buildDecisionMail(bill, DecisionReturn, "ราคา <ผิด> ต้อง 130", "https://app.example.test/")
	if !strings.Contains(m.Subject, "ส่งกลับให้แก้ไข") || !strings.Contains(m.Subject, "฿900.00") {
		t.Errorf("subject = %q", m.Subject)
	}
	if strings.Contains(m.HTML, "<ผิด>") || !strings.Contains(m.HTML, "&lt;ผิด&gt;") || strings.Contains(m.HTML, "<b>ป้า") {
		t.Error("note / customer not escaped")
	}
	if !strings.Contains(m.HTML, `href="https://app.example.test/bills/7"`) || !strings.Contains(m.Text, "https://app.example.test/bills/7") {
		t.Errorf("missing link: %s", m.Text)
	}
	if !strings.Contains(m.Text, "ราคา <ผิด> ต้อง 130") || !strings.Contains(m.Text, "09/12/2026 22:51") || !strings.Contains(m.Text, "อนุมัติอีกครั้ง") {
		t.Errorf("text part = %q", m.Text)
	}
	if n := buildDecisionMail(bill, DecisionReturn, "x", ""); strings.Contains(n.HTML, "href=") || strings.Contains(n.Text, "/bills/") {
		t.Error("no frontend URL must mean no link")
	}

	approved := bill
	approved.BookNo, approved.ReceiptNo = 2, 15
	a := buildDecisionMail(approved, DecisionApprove, "", "https://app.example.test")
	if !strings.Contains(a.Subject, "อนุมัติแล้ว") || !strings.Contains(a.Text, "เล่มที่ 2 เลขที่ 15") || strings.Contains(a.Text, "เหตุผล") {
		t.Errorf("approved mail = %q / %q", a.Subject, a.Text)
	}

	r := buildDecisionMail(bill, DecisionReject, "ลูกค้ายกเลิก", "https://app.example.test")
	if !strings.Contains(r.Subject, "ไม่ได้รับการอนุมัติ") || !strings.Contains(r.Text, "เหตุผล: ลูกค้ายกเลิก") || !strings.Contains(r.Text, "แก้ไขไม่ได้") {
		t.Errorf("rejected mail = %q / %q", r.Subject, r.Text)
	}
}
