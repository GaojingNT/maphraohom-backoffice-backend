package bill_module

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/config"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
)

// addScheduledEvent starts a bill's delivery history with its first ship
// date.
func addScheduledEvent(tx *gorm.DB, billID int, shipDate *time.Time, actor *int) error {
	return tx.Create(&models.BillDeliveryEvent{BillID: billID, Action: models.DeliveryEventScheduled, ToDate: shipDate, ActorID: actor}).Error
}

// DeliverySettings — see delivery.Load.
func (r Repository) DeliverySettings(ctx context.Context) (delivery.Settings, error) {
	settings, err := delivery.Load(r.db.WithContext(ctx))
	if err != nil {
		r.logger.Error(err.Error())
		exception.SqlErrorMessage = err.Error()
		return settings, exception.ErrDbQueryStatement
	}
	return settings, nil
}

// shipDateFor is the delivery day of a receipt bill approved now, its
// channel already validated.
func (s Service) shipDateFor(ctx context.Context, f dtos.Fulfillment, now time.Time) (*time.Time, []exception.ParameterError, error) {
	if f.FulfillmentType == nil {
		return nil, nil, nil
	}
	settings, err := s.billRepository().DeliverySettings(ctx)
	if err != nil {
		return nil, nil, err
	}
	day, errs := pickShipDate(settings, f, now)
	return day, errs, nil
}

// pickShipDate: a supplier bill always follows the cutoff; a stock bill takes
// the day the admin picked (today or later, closed days allowed), else the
// proposed one.
func pickShipDate(settings delivery.Settings, f dtos.Fulfillment, now time.Time) (*time.Time, []exception.ParameterError) {
	day, _ := settings.ShipDate(now, *f.FulfillmentType)
	if *f.FulfillmentType == models.FulfillmentStock && f.ShipDate != nil && *f.ShipDate != "" {
		picked, ok := delivery.ParseDay(*f.ShipDate)
		if !ok {
			return nil, []exception.ParameterError{{FailedField: "shipDate", Tag: "YYYY-MM-DD", Value: *f.ShipDate}}
		}
		if picked.Before(delivery.Today(now)) {
			return nil, []exception.ParameterError{{FailedField: "shipDate", Tag: "gte=today", Value: *f.ShipDate}}
		}
		day = picked
	}
	return &day, nil
}

var (
	thaiWeekdays = [...]string{"อาทิตย์", "จันทร์", "อังคาร", "พุธ", "พฤหัสบดี", "ศุกร์", "เสาร์"}
	thaiMonths   = [...]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
)

// thaiDay is a calendar date as "วันศุกร์ที่ 11 ธ.ค. 2569".
func thaiDay(day time.Time) string {
	return fmt.Sprintf("วัน%sที่ %d %s %d", thaiWeekdays[day.Weekday()], day.Day(), thaiMonths[day.Month()-1], day.Year()+543)
}

// buildDeliveryMail renders the email to a bill's issuer when its delivery is
// postponed (status waiting, with the new date) or failed, with the reason.
// Never mentions the channel — agents don't see it. Pure; every value from
// the bill is HTML-escaped.
func buildDeliveryMail(bill models.Bill, frontendURL string) approvalMail {
	title, accent, bg := "เลื่อนวันส่งสินค้า", "#e0a100", "#fff6e5"
	when := ""
	if bill.DeliveryStatus != nil && *bill.DeliveryStatus == models.DeliveryFailed {
		title, accent, bg = "จัดส่งสินค้าไม่สำเร็จ", "#c62828", "#fdecea"
		when = "ผู้ดูแลจะกำหนดวันส่งใหม่"
	} else if bill.ShipDate != nil {
		when = "กำหนดส่งใหม่: " + thaiDay(*bill.ShipDate)
	}
	subject := fmt.Sprintf("[มะพร้าวหอม] %s: %s เลขที่ %d", title, bill.CustomerName, bill.ReceiptNo)

	var linkHTML, linkText string
	if base := strings.TrimRight(strings.TrimSpace(frontendURL), "/"); base != "" {
		link := base + fmt.Sprintf("/bills/%d", bill.ID)
		linkHTML = fmt.Sprintf(`<p><a href="%s">เปิดบิล</a></p>`, html.EscapeString(link))
		linkText = "\nเปิดบิล: " + link + "\n"
	}
	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="th"><head><meta charset="utf-8"><title>%s</title></head>
<body><div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:1.5">
<p style="color:%s"><b>%s</b></p>
<p>ลูกค้า: %s<br>เล่มที่ %d เลขที่ %d<br><b>%s</b></p>
<p style="padding:8px 12px;background:%s;border-left:3px solid %s">เหตุผล: %s</p>
%s</div></body></html>`,
		html.EscapeString(subject), accent, title,
		html.EscapeString(bill.CustomerName), bill.BookNo, bill.ReceiptNo, when,
		bg, accent, html.EscapeString(bill.DeliveryNote), linkHTML)
	text := fmt.Sprintf("%s\n\nลูกค้า: %s\nเล่มที่ %d เลขที่ %d\n%s\n\nเหตุผล: %s\n%s",
		title, bill.CustomerName, bill.BookNo, bill.ReceiptNo, when, bill.DeliveryNote, linkText)
	return approvalMail{Subject: subject, HTML: body, Text: text}
}

// NotifyCreatorOfDelivery emails the bill's issuer that its delivery was
// postponed or failed — unless they did it themselves (actorID). Background,
// like notifyApprovers.
func (s Service) NotifyCreatorOfDelivery(billID int, actorID int) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		repo := s.billRepository()
		bill, err := repo.GetBillByID(ctx, billID, nil, false)
		if err != nil {
			s.log.Error(fmt.Sprintf("[Delivery] load bill %d for email: %v", billID, err))
			return
		}
		if bill.CreatedBy == nil || *bill.CreatedBy == actorID {
			return
		}
		recipient, err := repo.CreatorRecipient(ctx, billID)
		if err != nil {
			s.log.Error(fmt.Sprintf("[Delivery] load creator of bill %d: %v", billID, err))
			return
		}
		if recipient == nil {
			return
		}
		s.sendMail(billID, []approverRecipient{*recipient}, buildDeliveryMail(bill, config.Global.App.AppFrontendUrl))
	}()
}
