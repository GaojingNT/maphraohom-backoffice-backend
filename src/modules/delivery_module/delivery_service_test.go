package delivery_module

import (
	"strings"
	"testing"
	"time"

	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func TestValidateSettings(t *testing.T) {
	ok := SettingsResponse{SupplierCutoff: "15:00", StockCutoff: "09:30", ClosedWeekdays: []int{6, 0, 0}, Holidays: []string{"2026-12-31", "2026-12-31"}}
	row, days, errs := validateSettings(ok)
	if len(errs) > 0 || row.ClosedWeekdays != "0,6" || len(days) != 1 {
		t.Fatalf("got %+v %v %v", row, days, errs)
	}
	bad := map[string]SettingsResponse{
		"supplierCutoff": {SupplierCutoff: "25:00", StockCutoff: "15:00"},
		"stockCutoff":    {SupplierCutoff: "15:00", StockCutoff: ""},
		"closedWeekdays": {SupplierCutoff: "15:00", StockCutoff: "15:00", ClosedWeekdays: []int{0, 1, 2, 3, 4, 5, 6}},
		"holidays":       {SupplierCutoff: "15:00", StockCutoff: "15:00", Holidays: []string{"31/12/2026"}},
	}
	for field, dto := range bad {
		if _, _, errs := validateSettings(dto); len(errs) != 1 || errs[0].FailedField != field {
			t.Errorf("%s: errs = %+v", field, errs)
		}
	}
}

func TestValidateReschedule(t *testing.T) {
	now := time.Date(2026, 12, 11, 23, 0, 0, 0, delivery.Bangkok)
	if _, note, errs := validateReschedule(RescheduleBody{ShipDate: "2026-12-11", Note: " ขอเลื่อน "}, now); len(errs) > 0 || note != "ขอเลื่อน" {
		t.Errorf("today should be fine: %v %q", errs, note)
	}
	for _, b := range []RescheduleBody{
		{ShipDate: "2026-12-10", Note: "x"},
		{ShipDate: "", Note: "x"},
		{ShipDate: "2026-12-12", Note: "  "},
		{ShipDate: "2026-12-12", Note: strings.Repeat("ก", 501)},
	} {
		if _, _, errs := validateReschedule(b, now); len(errs) != 1 {
			t.Errorf("%+v: errs = %v", b, errs)
		}
	}
}

func TestChannels(t *testing.T) {
	sup, id := models.FulfillmentSupplier, 9
	former := models.Customer{Name: "เก่า"}
	former.ID = id
	bill := models.Bill{FulfillmentType: &sup, FulfillmentSupplierID: &id, FulfillmentSupplier: &former}
	current := models.Customer{Name: "ดัก", ShopBranch: "เจ๊ดัก"}
	current.ID = 3
	got := buildChannels([]models.Customer{current}, []models.Bill{bill, bill})
	if len(got) != 3 || got[0].Key != "stock" || got[1].Label != "เจ๊ดัก" || got[2] != (ChannelResponse{Key: "supplier:9", Label: "เก่า"}) {
		t.Errorf("got %+v", got)
	}
	if channelKey(bill) != "supplier:9" || channelKey(models.Bill{}) != "stock" {
		t.Error("wrong channel key")
	}
}
