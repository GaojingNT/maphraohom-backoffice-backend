package bill_module

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/config"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/mailer"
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

// pickShipDate: the day the admin picked (today or later, closed days
// allowed), else the one the channel's cutoff gives.
func pickShipDate(settings delivery.Settings, f dtos.Fulfillment, now time.Time) (*time.Time, []exception.ParameterError) {
	day, _ := settings.ShipDate(now, *f.FulfillmentType)
	if f.ShipDate != nil && *f.ShipDate != "" {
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

// buildDeliveryMail renders the email to a bill's issuer when its delivery
// date changes (status waiting, with the new date) or it failed, with the
// reason. Never mentions the channel — agents don't see it. Pure.
func buildDeliveryMail(bill models.Bill, frontendURL string) mailer.Message {
	c := mailer.Content{
		Tone:     mailer.ToneWarning,
		Status:   "เปลี่ยนวันส่ง",
		Title:    "แจ้งเปลี่ยนวันส่งสินค้า",
		Greeting: "เรียน คุณ" + personName(bill.Creator, "ตัวแทน"),
		Intro:    "ผู้ดูแลเปลี่ยนวันส่งสินค้าตามบิลของท่าน โดยมีรายละเอียดดังนี้",
		Rows: []mailer.Row{
			{Label: "เลขที่บิล", Value: fmt.Sprintf("เล่มที่ %d เลขที่ %d", bill.BookNo, bill.ReceiptNo)},
			{Label: "ลูกค้า", Value: bill.CustomerName},
		},
		Reason:    strings.TrimSpace(bill.DeliveryNote),
		LinkLabel: "เปิดบิล",
		Link:      billLink(frontendURL, bill.ID),
	}
	if bill.DeliveryStatus != nil && *bill.DeliveryStatus == models.DeliveryFailed {
		c.Tone, c.Status = mailer.ToneDanger, "ส่งไม่สำเร็จ"
		c.Title = "จัดส่งสินค้าไม่สำเร็จ"
		c.Intro = "การจัดส่งสินค้าตามบิลของท่านไม่สำเร็จ โดยมีรายละเอียดดังนี้"
		c.Closing = []string{"ผู้ดูแลจะกำหนดวันส่งใหม่และแจ้งให้ท่านทราบอีกครั้ง"}
	} else if bill.ShipDate != nil {
		c.Rows = append(c.Rows, mailer.Row{Label: "กำหนดส่งใหม่", Value: thaiDay(*bill.ShipDate)})
	}
	c.Subject = fmt.Sprintf("[มะพร้าวหอม] %s: %s เลขที่ %d", c.Title, bill.CustomerName, bill.ReceiptNo)
	return mailer.Render(c)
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
