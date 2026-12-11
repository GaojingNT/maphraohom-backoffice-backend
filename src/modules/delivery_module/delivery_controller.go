package delivery_module

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module"
)

func dbError(f *fiber.Ctx, err error) error {
	exception.SqlErrorMessage = err.Error()
	return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, exception.ErrDbQueryStatement)
}

func badParams(f *fiber.Ctx, errs ...exception.ParameterError) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
}

func badBody(f *fiber.Ctx, err error) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
}

// GetRound is one day's delivery round.
//
//	@Summary	Delivery round of a day
//	@Tags		Delivery Module (Version 1)
//	@Produce	json
//	@Param		date	query		string	false	"YYYY-MM-DD (default: today)"
//	@Success	200		{object}	RoundResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries [get]
func (c Controller) GetRound(f *fiber.Ctx) error {
	today := delivery.Today(time.Now())
	day := today
	if q := f.Query("date"); q != "" {
		var ok bool
		if day, ok = delivery.ParseDay(q); !ok {
			return badParams(f, exception.ParameterError{FailedField: "date", Tag: "YYYY-MM-DD", Value: q})
		}
	}
	todayKey, dayKey := today.Format(time.DateOnly), day.Format(time.DateOnly)

	settings, err := c.repo().Settings()
	if err != nil {
		return dbError(f, err)
	}
	bills, err := c.repo().BillsOn(dayKey)
	if err != nil {
		return dbError(f, err)
	}
	overdue, err := c.repo().Overdue(todayKey)
	if err != nil {
		return dbError(f, err)
	}
	counts, err := c.repo().CountByDay(todayKey, today.AddDate(0, 0, daysAhead).Format(time.DateOnly))
	if err != nil {
		return dbError(f, err)
	}
	suppliers, err := c.repo().Suppliers()
	if err != nil {
		return dbError(f, err)
	}

	days := make([]DayResponse, 0, daysAhead+1)
	for i := 0; i <= daysAhead; i++ {
		d := today.AddDate(0, 0, i)
		key := d.Format(time.DateOnly)
		days = append(days, DayResponse{Date: key, Closed: settings.IsClosed(d), Count: counts[key]})
	}
	return f.JSON(RoundResponse{
		Today:    todayKey,
		Date:     dayKey,
		Closed:   settings.IsClosed(day),
		Days:     days,
		Channels: buildChannels(suppliers, bills, overdue),
		Items:    makeDeliveries(bills),
		Overdue:  makeDeliveries(overdue),
	})
}

// GetCount is how many bills need shipping now (today's and overdue ones).
//
//	@Summary	Bills to ship now
//	@Tags		Delivery Module (Version 1)
//	@Produce	json
//	@Success	200	{object}	map[string]int
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/count [get]
func (c Controller) GetCount(f *fiber.Ctx) error {
	n, err := c.repo().DueCount(delivery.Today(time.Now()).Format(time.DateOnly))
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(fiber.Map{"count": n})
}

// GetProposal is when a bill approved right now would ship, per channel.
//
//	@Summary	Proposed ship dates
//	@Tags		Delivery Module (Version 1)
//	@Produce	json
//	@Success	200	{object}	ProposalsResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/proposal [get]
func (c Controller) GetProposal(f *fiber.Ctx) error {
	settings, err := c.repo().Settings()
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(buildProposals(settings, time.Now()))
}

// GetSettings is the cutoff times and closed days.
//
//	@Summary	Delivery settings
//	@Tags		Delivery Module (Version 1)
//	@Produce	json
//	@Success	200	{object}	SettingsResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/settings [get]
func (c Controller) GetSettings(f *fiber.Ctx) error {
	settings, err := c.repo().Settings()
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(makeSettings(settings))
}

// PutSettings replaces them. Ship dates already set don't move.
//
//	@Summary	Save delivery settings
//	@Tags		Delivery Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		body	body		SettingsResponse	true	"all settings"
//	@Success	200		{object}	SettingsResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/settings [put]
func (c Controller) PutSettings(f *fiber.Ctx) error {
	var dto SettingsResponse
	if err := f.BodyParser(&dto); err != nil {
		return badBody(f, err)
	}
	row, holidays, errs := validateSettings(dto)
	if len(errs) > 0 {
		return badParams(f, errs...)
	}
	by := access.FromCtx(f).UserID
	row.UpdatedBy = &by
	if err := c.repo().SaveSettings(row, holidays); err != nil {
		return dbError(f, err)
	}
	return c.GetSettings(f)
}

// ShipToday marks the given bills shipped — only those still waiting with a
// ship date of today; any other id is left alone. Returns the ids changed.
//
//	@Summary	Mark today's bills shipped
//	@Tags		Delivery Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		body	body		IDsBody	true	"bill ids"
//	@Success	200		{object}	IDsBody
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/ship-today [post]
func (c Controller) ShipToday(f *fiber.Ctx) error {
	return c.applyMany(f, change{
		Action: models.DeliveryEventShipped,
		From:   []string{models.DeliveryWaiting},
		Status: models.DeliveryShipped,
		OnlyOn: delivery.Today(time.Now()).Format(time.DateOnly),
	})
}

// Reopen turns shipped bills back to waiting (undo). Returns the ids changed.
//
//	@Summary	Undo shipped
//	@Tags		Delivery Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		body	body		IDsBody	true	"bill ids"
//	@Success	200		{object}	IDsBody
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/reopen [post]
func (c Controller) Reopen(f *fiber.Ctx) error {
	return c.applyMany(f, change{
		Action: models.DeliveryEventReopened,
		From:   []string{models.DeliveryShipped},
		Status: models.DeliveryWaiting,
	})
}

func (c Controller) applyMany(f *fiber.Ctx, ch change) error {
	var body IDsBody
	if err := f.BodyParser(&body); err != nil {
		return badBody(f, err)
	}
	if len(body.IDs) == 0 {
		return badParams(f, exception.ParameterError{FailedField: "ids", Tag: "required", Value: ""})
	}
	ch.Actor = access.FromCtx(f).UserID
	done, err := c.repo().apply(body.IDs, ch)
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(IDsBody{IDs: done})
}

// Ship marks one waiting bill shipped, whatever its round (overdue ones too).
//
//	@Summary	Mark a bill shipped
//	@Tags		Delivery Module (Version 1)
//	@Produce	json
//	@Param		id	path		int	true	"bill id"
//	@Success	200	{object}	DeliveryResponse
//	@Failure	409	{object}	exception.ErrorResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/{id}/ship [post]
func (c Controller) Ship(f *fiber.Ctx) error {
	return c.applyOne(f, change{
		Action: models.DeliveryEventShipped,
		From:   []string{models.DeliveryWaiting},
		Status: models.DeliveryShipped,
	}, false)
}

// Fail records that a waiting bill couldn't be delivered, with the reason,
// and emails its agent.
//
//	@Summary	Mark a delivery failed
//	@Tags		Delivery Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int			true	"bill id"
//	@Param		body	body		FailBody	true	"reason"
//	@Success	200		{object}	DeliveryResponse
//	@Failure	409		{object}	exception.ErrorResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/{id}/fail [post]
func (c Controller) Fail(f *fiber.Ctx) error {
	var body FailBody
	if err := f.BodyParser(&body); err != nil {
		return badBody(f, err)
	}
	note, errs := validateNote(body.Note)
	if len(errs) > 0 {
		return badParams(f, errs...)
	}
	return c.applyOne(f, change{
		Action: models.DeliveryEventFailed,
		From:   []string{models.DeliveryWaiting},
		Status: models.DeliveryFailed,
		Note:   &note,
	}, true)
}

// Reschedule gives a waiting or failed bill a new ship date, with the reason;
// it's waiting again. Emails its agent.
//
//	@Summary	Move a ship date
//	@Tags		Delivery Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int				true	"bill id"
//	@Param		body	body		RescheduleBody	true	"new date and reason"
//	@Success	200		{object}	DeliveryResponse
//	@Failure	409		{object}	exception.ErrorResponse
//	@Security	BearerAuth
//	@Router		/api/v1/deliveries/{id}/reschedule [post]
func (c Controller) Reschedule(f *fiber.Ctx) error {
	var body RescheduleBody
	if err := f.BodyParser(&body); err != nil {
		return badBody(f, err)
	}
	day, note, errs := validateReschedule(body, time.Now())
	if len(errs) > 0 {
		return badParams(f, errs...)
	}
	return c.applyOne(f, change{
		Action: models.DeliveryEventRescheduled,
		From:   []string{models.DeliveryWaiting, models.DeliveryFailed},
		Status: models.DeliveryWaiting,
		ToDate: &day,
		Note:   &note,
	}, true)
}

// applyOne makes a change on the bill in the path: 404 when it isn't in a
// round, 409 when its status doesn't allow the change (someone else got
// there first).
func (c Controller) applyOne(f *fiber.Ctx, ch change, notify bool) error {
	id, _ := f.ParamsInt("id")
	ch.Actor = access.FromCtx(f).UserID
	done, err := c.repo().apply([]int{id}, ch)
	if err != nil {
		return dbError(f, err)
	}
	bill, err := c.repo().Bill(id)
	if errors.Is(err, exception.ErrRecordNotFound) {
		return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
	}
	if err != nil {
		return dbError(f, err)
	}
	if len(done) == 0 {
		return exception.HttpErrorResponseMapping(f, fiber.StatusConflict, exception.DeliveryStatusResponseError, exception.ErrDeliveryStatus)
	}
	if notify {
		bill_module.NewService().NotifyCreatorOfDelivery(id, ch.Actor)
	}
	return f.JSON(makeDelivery(bill))
}
