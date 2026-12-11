package mailer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestBaht(t *testing.T) {
	for in, want := range map[string]string{"0": "฿0.00", "900": "฿900.00", "1260": "฿1,260.00", "1234567.5": "฿1,234,567.50", "-1500": "-฿1,500.00"} {
		if got := Baht(decimal.RequireFromString(in)); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestRenderEscapesEverything(t *testing.T) {
	const x = "<i>&"
	m := Render(Content{Subject: x, Tone: ToneInfo, Status: x, Title: x, Greeting: x, Intro: x, Rows: []Row{{x, x}},
		Items: []Item{{x, x, x}}, Reason: x, Closing: []string{x}, LinkLabel: x, Link: "https://a.test/?a=1&b=2"})
	if strings.Contains(m.HTML, "<i>") || strings.Contains(m.HTML, "%!") {
		t.Errorf("not escaped: %s", m.HTML)
	}
	if n := strings.Count(m.HTML, "&lt;i&gt;&amp;"); n != 13 {
		t.Errorf("%d escaped fields, want 13", n)
	}
	if !strings.Contains(m.Text, "เหตุผล: "+x) {
		t.Errorf("text = %s", m.Text)
	}
}

func TestLink(t *testing.T) {
	if got := Link(" https://a.test/ ", "/bills/1"); got != "https://a.test/bills/1" {
		t.Error(got)
	}
	if got := Link(" ", "/bills/1"); got != "" {
		t.Error(got)
	}
}

// The logo travels inside the message and the HTML refers to it.
func TestComposeEmbedsLogo(t *testing.T) {
	msg := Render(Content{Subject: "s", Title: "t"})
	if !strings.Contains(msg.HTML, `src="cid:logo.png"`) {
		t.Error("no logo in the HTML")
	}
	var raw bytes.Buffer
	if _, err := compose("a@example.test", "b@example.test", msg).WriteTo(&raw); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"multipart/related", "multipart/alternative", "text/plain", "text/html", "Content-ID: <logo.png>", "image/png"} {
		if !strings.Contains(raw.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}
