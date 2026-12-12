package delivery_module

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// daysAhead is how many days after today the round page's strip shows.
const daysAhead = 3

// maxNote is the longest reason accepted (runes) — the column is varchar(500).
const maxNote = 500

// maxHolidays caps the extra holiday list.
const maxHolidays = 200

type (
	// ItemResponse is one product line to prepare.
	ItemResponse struct {
		ProductID   int             `json:"productId"`
		ProductName string          `json:"productName"`
		Quantity    decimal.Decimal `json:"quantity"`
		Unit        string          `json:"unit"`
	}

	// DeliveryResponse is one bill of a round, with what the packer and the
	// supplier need.
	DeliveryResponse struct {
		ID                 int    `json:"id"`
		BookNo             int    `json:"bookNo"`
		ReceiptNo          int    `json:"receiptNo"`
		CustomerName       string `json:"customerName"`
		CustomerShopBranch string `json:"customerShopBranch"`
		CustomerAddress    string `json:"customerAddress"`
		CustomerPhone      string `json:"customerPhone"`
		CustomerPhone2     string `json:"customerPhone2"`
		CustomerNote       string `json:"customerNote"`
		// Where it goes: the bill's ship-to, else customerAddress.
		ShipAddress    string         `json:"shipAddress"`
		Items          []ItemResponse `json:"items"`
		DeliveryStatus string         `json:"deliveryStatus"`
		ShipDate       string         `json:"shipDate"`
		DeliveryNote   string         `json:"deliveryNote"`
		ShippedAt      *time.Time     `json:"shippedAt"`
		// Channel is a ChannelResponse key.
		Channel   string `json:"channel"`
		CreatedBy string `json:"createdBy"`
	}

	// ChannelResponse is a way goods go out: "stock" or "supplier:<id>".
	// Label is คลัง, or the supplier's shop name / branch (their name when
	// they have none).
	ChannelResponse struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	}

	// DayResponse is one day of the strip.
	DayResponse struct {
		Date   string `json:"date"`
		Closed bool   `json:"closed"`
		Count  int    `json:"count"`
	}

	// RoundResponse is GET /deliveries.
	RoundResponse struct {
		Today    string             `json:"today"`
		Date     string             `json:"date"`
		Closed   bool               `json:"closed"`
		Days     []DayResponse      `json:"days"`
		Channels []ChannelResponse  `json:"channels"`
		Items    []DeliveryResponse `json:"items"`
		// Overdue are bills of earlier rounds still waiting or failed.
		Overdue []DeliveryResponse `json:"overdue"`
	}

	// SettingsResponse is GET/PUT /deliveries/settings.
	SettingsResponse struct {
		SupplierCutoff string   `json:"supplierCutoff"`
		StockCutoff    string   `json:"stockCutoff"`
		ClosedWeekdays []int    `json:"closedWeekdays"` // 0 = Sunday
		Holidays       []string `json:"holidays"`       // "YYYY-MM-DD", sorted
	}

	// ProposalResponse is when a bill approved right now would ship.
	ProposalResponse struct {
		ShipDate string `json:"shipDate"`
		Cutoff   string `json:"cutoff"`
		// Reason: in_time / after_cutoff / closed_day.
		Reason string `json:"reason"`
	}

	// ProposalsResponse is GET /deliveries/proposal. The closed days let the
	// date picker warn about one.
	ProposalsResponse struct {
		Today          string           `json:"today"`
		Stock          ProposalResponse `json:"stock"`
		Supplier       ProposalResponse `json:"supplier"`
		ClosedWeekdays []int            `json:"closedWeekdays"`
		Holidays       []string         `json:"holidays"`
	}

	// IDsBody lists bills.
	IDsBody struct {
		IDs []int `json:"ids"`
	}

	// FailBody / RescheduleBody: the note (reason) is required.
	FailBody struct {
		Note string `json:"note"`
	}
	RescheduleBody struct {
		ShipDate string `json:"shipDate"`
		Note     string `json:"note"`
	}
)

func channelKey(bill models.Bill) string {
	if bill.FulfillmentType != nil && *bill.FulfillmentType == models.FulfillmentSupplier && bill.FulfillmentSupplierID != nil {
		return fmt.Sprintf("supplier:%d", *bill.FulfillmentSupplierID)
	}
	return models.FulfillmentStock
}

func or(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func supplierLabel(c models.Customer) string {
	if shop := strings.TrimSpace(c.ShopBranch); shop != "" {
		return shop
	}
	return c.Name
}

// buildChannels lists the warehouse, the current suppliers, and any former
// supplier a listed bill still ships with.
func buildChannels(suppliers []models.Customer, bills ...[]models.Bill) []ChannelResponse {
	out := []ChannelResponse{{Key: models.FulfillmentStock, Label: "คลัง"}}
	seen := map[int]bool{}
	add := func(c models.Customer) {
		if !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, ChannelResponse{Key: fmt.Sprintf("supplier:%d", c.ID), Label: supplierLabel(c)})
		}
	}
	for _, s := range suppliers {
		add(s)
	}
	for _, list := range bills {
		for _, b := range list {
			if b.FulfillmentSupplier != nil {
				add(*b.FulfillmentSupplier)
			}
		}
	}
	return out
}

func makeDelivery(b models.Bill) DeliveryResponse {
	r := DeliveryResponse{
		ID: b.ID, BookNo: b.BookNo, ReceiptNo: b.ReceiptNo,
		CustomerName: b.CustomerName, CustomerShopBranch: b.CustomerShopBranch, CustomerAddress: b.CustomerAddress,
		CustomerPhone: b.CustomerPhone, CustomerPhone2: b.CustomerPhone2, CustomerNote: b.CustomerNote,
		ShipAddress: or(b.ShipAddress, b.CustomerAddress),
		Items:       make([]ItemResponse, 0, len(b.Items)), DeliveryNote: b.DeliveryNote, ShippedAt: b.ShippedAt,
		Channel: channelKey(b),
	}
	if b.DeliveryStatus != nil {
		r.DeliveryStatus = *b.DeliveryStatus
	}
	if b.ShipDate != nil {
		r.ShipDate = b.ShipDate.Format(time.DateOnly)
	}
	if b.Creator != nil {
		r.CreatedBy = strings.TrimSpace(b.Creator.FirstName + " " + b.Creator.LastName)
	}
	for _, it := range b.Items {
		name := ""
		if it.Product != nil {
			name = it.Product.Name
		}
		r.Items = append(r.Items, ItemResponse{ProductID: it.ProductID, ProductName: name, Quantity: it.Quantity, Unit: it.Unit})
	}
	return r
}

func makeDeliveries(bills []models.Bill) []DeliveryResponse {
	out := make([]DeliveryResponse, 0, len(bills))
	for _, b := range bills {
		out = append(out, makeDelivery(b))
	}
	return out
}

func sortedHolidays(s delivery.Settings) []string {
	out := make([]string, 0, len(s.Holidays))
	for d := range s.Holidays {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func makeSettings(s delivery.Settings) SettingsResponse {
	return SettingsResponse{SupplierCutoff: s.SupplierCutoff, StockCutoff: s.StockCutoff, ClosedWeekdays: s.ClosedWeekdays, Holidays: sortedHolidays(s)}
}

func buildProposals(s delivery.Settings, now time.Time) ProposalsResponse {
	propose := func(channel string) ProposalResponse {
		day, reason := s.ShipDate(now, channel)
		return ProposalResponse{ShipDate: day.Format(time.DateOnly), Cutoff: s.Cutoff(channel), Reason: reason}
	}
	return ProposalsResponse{
		Today:          delivery.Today(now).Format(time.DateOnly),
		Stock:          propose(models.FulfillmentStock),
		Supplier:       propose(models.FulfillmentSupplier),
		ClosedWeekdays: s.ClosedWeekdays,
		Holidays:       sortedHolidays(s),
	}
}

// validateSettings checks a PUT /deliveries/settings body and turns it into
// rows. At least one weekday must stay open, or no ship date could be found.
func validateSettings(dto SettingsResponse) (models.DeliverySettings, []time.Time, []exception.ParameterError) {
	var errs []exception.ParameterError
	for _, c := range []struct{ field, v string }{{"supplierCutoff", dto.SupplierCutoff}, {"stockCutoff", dto.StockCutoff}} {
		if !delivery.ValidCutoff(c.v) {
			errs = append(errs, exception.ParameterError{FailedField: c.field, Tag: "HH:MM", Value: c.v})
		}
	}
	open := [7]bool{true, true, true, true, true, true, true}
	for _, d := range dto.ClosedWeekdays {
		if d < 0 || d > 6 {
			errs = append(errs, exception.ParameterError{FailedField: "closedWeekdays", Tag: "0-6", Value: fmt.Sprint(d)})
			continue
		}
		open[d] = false
	}
	if open == [7]bool{} {
		errs = append(errs, exception.ParameterError{FailedField: "closedWeekdays", Tag: "max=6", Value: ""})
	}
	if len(dto.Holidays) > maxHolidays {
		errs = append(errs, exception.ParameterError{FailedField: "holidays", Tag: fmt.Sprintf("max=%d", maxHolidays), Value: ""})
	}
	days := []time.Time{}
	seen := map[string]bool{}
	for _, v := range dto.Holidays {
		day, ok := delivery.ParseDay(v)
		if !ok {
			errs = append(errs, exception.ParameterError{FailedField: "holidays", Tag: "YYYY-MM-DD", Value: v})
		} else if !seen[v] {
			seen[v] = true
			days = append(days, day)
		}
	}
	return models.DeliverySettings{
		SupplierCutoff: dto.SupplierCutoff,
		StockCutoff:    dto.StockCutoff,
		ClosedWeekdays: delivery.FormatWeekdays(dto.ClosedWeekdays),
	}, days, errs
}

// validateNote trims the reason — required, ≤ 500 characters.
func validateNote(note string) (string, []exception.ParameterError) {
	note = strings.TrimSpace(note)
	if note == "" {
		return note, []exception.ParameterError{{FailedField: "note", Tag: "required", Value: ""}}
	}
	if len([]rune(note)) > maxNote {
		return note, []exception.ParameterError{{FailedField: "note", Tag: "max=500", Value: ""}}
	}
	return note, nil
}

// validateReschedule checks a new ship date (today or later; a closed day is
// allowed — the admin was warned) and its reason.
func validateReschedule(body RescheduleBody, now time.Time) (time.Time, string, []exception.ParameterError) {
	note, errs := validateNote(body.Note)
	day, ok := delivery.ParseDay(body.ShipDate)
	if !ok {
		errs = append(errs, exception.ParameterError{FailedField: "shipDate", Tag: "YYYY-MM-DD", Value: body.ShipDate})
	} else if day.Before(delivery.Today(now)) {
		errs = append(errs, exception.ParameterError{FailedField: "shipDate", Tag: "gte=today", Value: body.ShipDate})
	}
	return day, note, errs
}
