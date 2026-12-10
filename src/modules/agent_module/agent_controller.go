package agent_module

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/validator"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func dbError(f *fiber.Ctx, err error) error {
	exception.SqlErrorMessage = err.Error()
	return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, exception.ErrDbQueryStatement)
}

func badParam(f *fiber.Ctx, field string, tag string, value string) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, exception.ParameterError{
		FailedField: field,
		Tag:         tag,
		Value:       value,
	})
}

func notFound(f *fiber.Ctx) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, exception.ErrRecordNotFound)
}

// agentWriteError maps CreateAgent/UpdateAgent failures to responses.
func agentWriteError(f *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, exception.ErrRecordNotFound):
		return notFound(f)
	case errors.Is(err, exception.ErrEmailAlreadyTaken):
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.EmailAlreadyTakenResponseError, err)
	case errors.Is(err, errStoreNotFound):
		return badParam(f, "storeId", "exists", "")
	default:
		return dbError(f, err)
	}
}

// phonePattern: digits with the usual separators.
var phonePattern = regexp.MustCompile(`^[0-9+\-\s()]{0,30}$`)

// identityFieldErrors validates an agent's phone (digits and separators)
// and national ID: empty (not set) or a valid 13-digit Thai ID (dashes and
// spaces are ignored).
func identityFieldErrors(phone string, nationalID string) []exception.ParameterError {
	var errs []exception.ParameterError
	if !phonePattern.MatchString(strings.TrimSpace(phone)) {
		errs = append(errs, exception.ParameterError{FailedField: "phone", Tag: "phone", Value: phone})
	}
	id := models.NormalizeNationalID(nationalID)
	if id != "" && !models.ValidNationalID(id) {
		errs = append(errs, exception.ParameterError{FailedField: "nationalId", Tag: "thai_national_id", Value: ""})
	}
	return errs
}

// GetAgents lists every agent with their store.
//
//	@Summary	List agents
//	@Tags		Agent Module (Version 1)
//	@Produce	json
//	@Success	200	{array}	AgentResponse
//	@Security	BearerAuth
//	@Router		/api/v1/agents [get]
func (c Controller) GetAgents(f *fiber.Ctx) error {
	agents, err := c.repo().ListAgents()
	if err != nil {
		return dbError(f, err)
	}
	ids := make([]int, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.ID)
	}
	statuses, err := models.AgreementStatuses(c.m.db, ids)
	if err != nil {
		return dbError(f, err)
	}
	out := make([]AgentResponse, 0, len(agents))
	for _, agent := range agents {
		resp := makeAgentResponse(agent, false)
		resp.AgreementStatus = statuses[agent.ID]
		out = append(out, resp)
	}
	return f.JSON(out)
}

// GetAgent returns one agent.
//
//	@Summary	Get agent
//	@Tags		Agent Module (Version 1)
//	@Produce	json
//	@Param		id	path		int	true	"agent (user) id"
//	@Success	200	{object}	AgentResponse
//	@Security	BearerAuth
//	@Router		/api/v1/agents/{id} [get]
func (c Controller) GetAgent(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	agent, err := c.repo().GetAgent(id)
	if err != nil {
		if errors.Is(err, exception.ErrRecordNotFound) {
			return notFound(f)
		}
		return dbError(f, err)
	}
	statuses, err := models.AgreementStatuses(c.m.db, []int{agent.ID})
	if err != nil {
		return dbError(f, err)
	}
	resp := makeAgentResponse(agent, true)
	resp.AgreementStatus = statuses[agent.ID]
	return f.JSON(resp)
}

// CreateAgent creates an agent account bound to one store.
//
//	@Summary	Create agent
//	@Tags		Agent Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		body	body		CreateAgent	true	"agent"
//	@Success	201		{object}	AgentResponse
//	@Security	BearerAuth
//	@Router		/api/v1/agents [post]
func (c Controller) CreateAgent(f *fiber.Ctx) error {
	dto := new(CreateAgent)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	if errs := validator.Validate(*dto); errs != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
	}
	if errs := identityFieldErrors(dto.Phone, dto.NationalID); len(errs) > 0 {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
	}
	agent, err := c.repo().CreateAgent(*dto, access.FromCtx(f).UserID)
	if err != nil {
		return agentWriteError(f, err)
	}
	return f.Status(fiber.StatusCreated).JSON(makeAgentResponse(agent, true))
}

// UpdateAgent edits an agent's name, email, store and active flag.
//
//	@Summary	Update agent
//	@Tags		Agent Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int			true	"agent (user) id"
//	@Param		body	body		UpdateAgent	true	"agent"
//	@Success	200		{object}	AgentResponse
//	@Security	BearerAuth
//	@Router		/api/v1/agents/{id} [put]
func (c Controller) UpdateAgent(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	dto := new(UpdateAgent)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	if errs := validator.Validate(*dto); errs != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
	}
	if errs := identityFieldErrors(dto.Phone, dto.NationalID); len(errs) > 0 {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
	}
	agent, err := c.repo().UpdateAgent(id, *dto)
	if err != nil {
		return agentWriteError(f, err)
	}
	return f.JSON(makeAgentResponse(agent, true))
}

// ResetAgentPassword sets a new password for an agent.
//
//	@Summary	Reset agent password
//	@Tags		Agent Module (Version 1)
//	@Accept		json
//	@Param		id		path	int					true	"agent (user) id"
//	@Param		body	body	ResetAgentPassword	true	"new password"
//	@Success	204
//	@Security	BearerAuth
//	@Router		/api/v1/agents/{id}/password [put]
func (c Controller) ResetAgentPassword(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	dto := new(ResetAgentPassword)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	if errs := validator.Validate(*dto); errs != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
	}
	if err := c.repo().ResetAgentPassword(id, dto.Password); err != nil {
		if errors.Is(err, exception.ErrRecordNotFound) {
			return notFound(f)
		}
		return dbError(f, err)
	}
	return f.SendStatus(fiber.StatusNoContent)
}

// GetTargets lists every agent's target for a month.
//
//	@Summary	List agent targets (kg)
//	@Tags		Agent Module (Version 1)
//	@Produce	json
//	@Param		period	query	string	false	"YYYY-MM (default: this month)"
//	@Success	200		{array}	AgentTargetRow
//	@Security	BearerAuth
//	@Router		/api/v1/agents/targets [get]
func (c Controller) GetTargets(f *fiber.Ctx) error {
	period, _, _, _, err := parsePeriod(f.Query("period"), time.Now())
	if err != nil {
		return badParam(f, "period", "YYYY-MM", f.Query("period"))
	}
	agents, err := c.repo().ListAgents()
	if err != nil {
		return dbError(f, err)
	}
	targets, err := c.repo().TargetsFor(period)
	if err != nil {
		return dbError(f, err)
	}
	out := make([]AgentTargetRow, 0, len(agents))
	for _, agent := range agents {
		row := AgentTargetRow{AgentID: agent.ID, FirstName: agent.FirstName, LastName: agent.LastName, Avatar: avatarURL(agent.Avatar), IsActive: agent.IsActive, Period: period}
		if t, ok := targets[agent.ID]; ok {
			t := t
			row.TargetKg = &t
		}
		out = append(out, row)
	}
	return f.JSON(out)
}

// SetTarget creates or replaces an agent's target for a month.
//
//	@Summary	Set agent target
//	@Tags		Agent Module (Version 1)
//	@Accept		json
//	@Param		id		path	int			true	"agent (user) id"
//	@Param		period	path	string		true	"YYYY-MM"
//	@Param		body	body	SetTarget	true	"target"
//	@Success	204
//	@Security	BearerAuth
//	@Router		/api/v1/agents/{id}/targets/{period} [put]
func (c Controller) SetTarget(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	period, _, _, _, err := parsePeriod(f.Params("period"), time.Now())
	if err != nil || f.Params("period") == "" {
		return badParam(f, "period", "YYYY-MM", f.Params("period"))
	}
	dto := new(SetTarget)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	if dto.TargetKg.IsNegative() {
		return badParam(f, "targetKg", "gte=0", dto.TargetKg.String())
	}
	if err := c.repo().SetTarget(id, period, dto.TargetKg.Round(3), access.FromCtx(f).UserID); err != nil {
		if errors.Is(err, exception.ErrRecordNotFound) {
			return notFound(f)
		}
		return dbError(f, err)
	}
	return f.SendStatus(fiber.StatusNoContent)
}

// CopyPreviousTargets gives every agent without a target this month the
// one they had last month.
//
//	@Summary	Copy last month's targets
//	@Tags		Agent Module (Version 1)
//	@Produce	json
//	@Param		period	query	string	false	"YYYY-MM to fill (default: this month)"
//	@Success	200
//	@Security	BearerAuth
//	@Router		/api/v1/agents/targets/copy-previous [post]
func (c Controller) CopyPreviousTargets(f *fiber.Ctx) error {
	period, _, _, previous, err := parsePeriod(f.Query("period"), time.Now())
	if err != nil {
		return badParam(f, "period", "YYYY-MM", f.Query("period"))
	}
	created, err := c.repo().CopyPreviousTargets(period, previous, access.FromCtx(f).UserID)
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(fiber.Map{"period": period, "copiedFrom": previous, "created": created})
}

// GetAgentDashboard is each agent's performance for a month: coconut-meat
// sales vs target, plus coconut-water and other sales. With
// dashboard:view:any it covers every agent; with dashboard:view:own only
// the caller.
//
//	@Summary	Agent performance dashboard
//	@Tags		Agent Module (Version 1)
//	@Produce	json
//	@Param		period	query		string	false	"YYYY-MM (default: this month)"
//	@Success	200		{object}	DashboardResponse
//	@Security	BearerAuth
//	@Router		/api/v1/dashboard/agents [get]
func (c Controller) GetAgentDashboard(f *fiber.Ctx) error {
	period, from, to, _, err := parsePeriod(f.Query("period"), time.Now())
	if err != nil {
		return badParam(f, "period", "YYYY-MM", f.Query("period"))
	}

	a := access.FromCtx(f)
	var agents []models.User
	if a.Can(models.PermDashboardViewAny) {
		agents, err = c.repo().ListAgents()
	} else {
		var self models.User
		self, err = c.repo().GetUser(a.UserID)
		agents = []models.User{self}
	}
	if err != nil {
		return dbError(f, err)
	}

	ids := make([]int, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.ID)
	}
	sales, err := c.repo().SalesFor(from, to, ids)
	if err != nil {
		return dbError(f, err)
	}
	targets, err := c.repo().TargetsFor(period)
	if err != nil {
		return dbError(f, err)
	}
	// Without target:view:own an own-only dashboard shows sales only.
	if !a.Can(models.PermDashboardViewAny) && !a.Can(models.PermTargetViewOwn) {
		targets = nil
	}

	return f.JSON(buildDashboard(period, agents, targets, sales, avatarURL))
}
