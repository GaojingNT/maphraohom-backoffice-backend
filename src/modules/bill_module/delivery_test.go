package bill_module

import (
	"strings"
	"testing"
	"time"

	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/mailer"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
)

func textPtr(v string) *string { return &v }

func TestPickShipDate(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 30, 0, 0, delivery.Bangkok) // Friday, after the cutoff
	cases := []struct {
		name, channel string
		picked        *string
		want, errTag  string
	}{
		{"supplier follows the cutoff", models.FulfillmentSupplier, nil, "2026-12-12", ""},
		{"supplier today after the cutoff", models.FulfillmentSupplier, textPtr("2026-12-11"), "2026-12-11", ""},
		{"supplier on a later day", models.FulfillmentSupplier, textPtr("2026-12-20"), "2026-12-20", ""},
		{"supplier in the past", models.FulfillmentSupplier, textPtr("2026-12-10"), "", "gte=today"},
		{"stock default is the proposal", models.FulfillmentStock, nil, "2026-12-12", ""},
		{"stock today after the cutoff", models.FulfillmentStock, textPtr("2026-12-11"), "2026-12-11", ""},
		{"stock on a closed day", models.FulfillmentStock, textPtr("2026-12-13"), "2026-12-13", ""},
		{"stock in the past", models.FulfillmentStock, textPtr("2026-12-10"), "", "gte=today"},
		{"stock not a date", models.FulfillmentStock, textPtr("2026-13-40"), "", "YYYY-MM-DD"},
	}
	for _, c := range cases {
		day, errs := pickShipDate(delivery.DefaultSettings(), dtos.Fulfillment{FulfillmentType: &c.channel, ShipDate: c.picked}, now)
		if c.errTag != "" {
			if len(errs) != 1 || errs[0].Tag != c.errTag || errs[0].FailedField != "shipDate" {
				t.Errorf("%s: errs = %+v", c.name, errs)
			}
			continue
		}
		if len(errs) > 0 || day.Format(time.DateOnly) != c.want {
			t.Errorf("%s: got %v %+v, want %s", c.name, day, errs, c.want)
		}
	}
}

func TestNewBillDelivery(t *testing.T) {
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, delivery.Bangkok)
	tracked := newBill(CreateBillInput{Approved: true, ShipDate: &day}, 1, 1, 1)
	if tracked.DeliveryStatus == nil || *tracked.DeliveryStatus != models.DeliveryWaiting || tracked.ShipDate == nil {
		t.Errorf("approved bill not scheduled: %+v", tracked)
	}
	if pending := newBill(CreateBillInput{ShipDate: &day}, 0, 0, 1); pending.DeliveryStatus != nil || pending.ShipDate != nil {
		t.Error("a pending bill must not be scheduled")
	}
}

func TestBuildDeliveryMail(t *testing.T) {
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	channel := models.FulfillmentSupplier
	bill := models.Bill{CustomerName: "<b>ร้าน</b>", BookNo: 2, ReceiptNo: 7, DeliveryNote: "รถ<เสีย>", ShipDate: &day,
		DeliveryStatus: textPtr(models.DeliveryWaiting), FulfillmentType: &channel, FulfillmentSupplier: &models.Customer{Name: "เจ๊ดัก"}}
	mail := buildDeliveryMail(bill, "https://app.test/")
	for _, want := range []string{"แจ้งเปลี่ยนวันส่ง", "วันจันทร์ที่ 14 ธ.ค. 2569", "&lt;b&gt;ร้าน", "รถ&lt;เสีย&gt;"} {
		if !strings.Contains(mail.Subject+mail.HTML, want) {
			t.Errorf("missing %q", want)
		}
	}
	bill.DeliveryStatus = textPtr(models.DeliveryFailed)
	failed := buildDeliveryMail(bill, "")
	if !strings.Contains(failed.Text, "ไม่สำเร็จ") || strings.Contains(failed.Text, "14 ธ.ค.") {
		t.Errorf("failed mail: %s", failed.Text)
	}
	for _, m := range []mailer.Message{mail, failed} {
		for _, leak := range []string{"เจ๊ดัก", "ฝากส่ง", "คลัง"} {
			if strings.Contains(m.Subject+m.HTML+m.Text, leak) {
				t.Errorf("mail leaks the channel: %q", leak)
			}
		}
	}
}
