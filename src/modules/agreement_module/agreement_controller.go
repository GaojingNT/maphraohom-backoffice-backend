package agreement_module

import (
	"errors"
	"mime"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/config"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/http_response"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/mailer"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func dbError(f *fiber.Ctx, err error) error {
	exception.SqlErrorMessage = err.Error()
	return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, exception.ErrDbQueryStatement)
}

func badParam(f *fiber.Ctx, errs ...exception.ParameterError) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
}

func forbidden(f *fiber.Ctx) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusForbidden, exception.ForbiddenResponseError, exception.ErrForbidden)
}

// writeError maps the service's errors to responses.
func writeError(f *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errNotAgent):
		return forbidden(f)
	case errors.Is(err, exception.ErrRecordNotFound):
		return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
	case errors.Is(err, exception.ErrAgreementAlreadySigned):
		return exception.HttpErrorResponseMapping(f, fiber.StatusConflict, exception.AgreementAlreadySignedResponseError, err)
	case errors.Is(err, exception.ErrAgreementNotSigned):
		return exception.HttpErrorResponseMapping(f, fiber.StatusConflict, exception.AgreementNotSignedResponseError, err)
	case errors.Is(err, exception.ErrUnsupportedImageType):
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.UnsupportedImageTypeResponseError, err)
	case errors.Is(err, exception.ErrImageFileTooLarge):
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.ImageFileTooLargeResponseError, err)
	default:
		return dbError(f, err)
	}
}

// clientIP is the address the request came from: the first X-Forwarded-For
// entry (the frontend's gateway and the reverse proxy pass it on), else
// the connection's peer.
func clientIP(f *fiber.Ctx) (ip string, forwardedFor string) {
	forwardedFor = strings.TrimSpace(f.Get(fiber.HeaderXForwardedFor))
	if forwardedFor != "" {
		if first := strings.TrimSpace(strings.Split(forwardedFor, ",")[0]); first != "" {
			return first, forwardedFor
		}
	}
	return f.IP(), forwardedFor
}

// GetMyAgreement is GET /me/agreement: whether the signed-in user still has
// to sign, their latest signing, and their details (to prefill the form).
func (c Controller) GetMyAgreement(f *fiber.Ctx) error {
	a := access.FromCtx(f)
	resp, err := c.service().MyAgreement(a.UserID, a.Role)
	if err != nil {
		return writeError(f, err)
	}
	return f.JSON(resp)
}

// UploadFile is POST /me/agreement/files (multipart: file, kind =
// bank_book | id_card). Returns the private key to send with the form.
func (c Controller) UploadFile(f *fiber.Ctx) error {
	a := access.FromCtx(f)
	kind := f.FormValue("kind")
	if kind != KindBankBook && kind != KindIDCard {
		return badParam(f, exception.ParameterError{FailedField: "kind", Tag: "oneof", Value: kind})
	}
	file, err := f.FormFile("file")
	if err != nil {
		return badParam(f, exception.ParameterError{FailedField: "file", Tag: "required"})
	}
	resp, err := c.service().Upload(a.UserID, a.Role, kind, file)
	if err != nil {
		return writeError(f, err)
	}
	return f.Status(fiber.StatusCreated).JSON(resp)
}

// SubmitAgreement is POST /me/agreement: save the details and sign.
func (c Controller) SubmitAgreement(f *fiber.Ctx) error {
	a := access.FromCtx(f)
	if a.Role != models.RoleAgent {
		return forbidden(f)
	}
	var dto SubmitAgreement
	if err := f.BodyParser(&dto); err != nil {
		return badParam(f)
	}
	normalize(&dto.AgreementData)
	now := time.Now()
	if errs := validateSubmit(dto, a.UserID, now); len(errs) > 0 {
		return badParam(f, errs...)
	}
	ip, forwardedFor := clientIP(f)
	svc := c.service()
	if _, err := svc.Submit(a.UserID, a.Role, dto, ip, forwardedFor, f.Get(fiber.HeaderUserAgent), now); err != nil {
		return writeError(f, err)
	}
	svc.notifySigned(a.UserID, config.Global.App.AppFrontendUrl)
	resp, err := svc.MyAgreement(a.UserID, a.Role)
	if err != nil {
		return writeError(f, err)
	}
	return f.Status(fiber.StatusCreated).JSON(resp)
}

// GetFile is GET /agreement-files/agreements/<userID>/<name>: one agreement
// document, for its owner or an admin (user:view) only.
func (c Controller) GetFile(f *fiber.Ctx) error {
	key := f.Params("*")
	parts := strings.Split(key, "/")
	if strings.Contains(key, "..") || len(parts) != 3 || parts[0] != "agreements" || parts[2] == "" {
		return badParam(f)
	}
	owner, err := strconv.Atoi(parts[1])
	if err != nil {
		return badParam(f)
	}
	a := access.FromCtx(f)
	if a.UserID != owner && !a.Can(models.PermUserView) {
		return forbidden(f)
	}
	file, err := c.service().fs.Get(f.Context(), key)
	if err != nil {
		if os.IsNotExist(err) {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return dbError(f, err)
	}
	// fasthttp closes the stream once sent (see file_module.GetFile).
	if ct := mime.TypeByExtension(filepath.Ext(key)); ct != "" {
		f.Set(fiber.HeaderContentType, ct)
	}
	f.Set(fiber.HeaderCacheControl, "private, no-store")
	return f.SendStream(file)
}

func agentID(f *fiber.Ctx) (int, bool) {
	id, err := strconv.Atoi(f.Params("id"))
	return id, err == nil && id > 0
}

// GetAgentAgreement is GET /agents/:id/agreement (admins).
func (c Controller) GetAgentAgreement(f *fiber.Ctx) error {
	id, ok := agentID(f)
	if !ok {
		return badParam(f, exception.ParameterError{FailedField: "id", Tag: "number"})
	}
	resp, err := c.service().AgentAgreement(id)
	if err != nil {
		return writeError(f, err)
	}
	return f.JSON(resp)
}

// VerifyAgentAgreement is POST /agents/:id/agreement/verify: the admin has
// checked the bank book and ID card. The agent is emailed, once.
func (c Controller) VerifyAgentAgreement(f *fiber.Ctx) error {
	id, ok := agentID(f)
	if !ok {
		return badParam(f, exception.ParameterError{FailedField: "id", Tag: "number"})
	}
	svc := c.service()
	changed, err := svc.Verify(id, access.FromCtx(f).UserID, time.Now())
	if err != nil {
		return writeError(f, err)
	}
	if changed {
		svc.notifyAgent(id, func(agent models.User) mailer.Message {
			return buildVerifiedMail(agent, config.Global.App.AppFrontendUrl)
		})
	}
	return http_response.HttpOkResponse(f, "OK", "Agreement verified")
}

// ReopenAgentAgreement is POST /agents/:id/agreement/reopen: the agent has
// to fill the form in again on their next request, and is emailed why.
func (c Controller) ReopenAgentAgreement(f *fiber.Ctx) error {
	id, ok := agentID(f)
	if !ok {
		return badParam(f, exception.ParameterError{FailedField: "id", Tag: "number"})
	}
	var dto ReopenAgreement
	if len(f.Body()) > 0 {
		if err := f.BodyParser(&dto); err != nil {
			return badParam(f)
		}
	}
	dto.Note = strings.TrimSpace(dto.Note)
	if len([]rune(dto.Note)) > 500 {
		return badParam(f, exception.ParameterError{FailedField: "note", Tag: "max"})
	}
	svc := c.service()
	if err := svc.Reopen(id, access.FromCtx(f).UserID, dto.Note, time.Now()); err != nil {
		return writeError(f, err)
	}
	svc.notifyAgent(id, func(agent models.User) mailer.Message {
		return buildReopenedMail(agent, dto.Note, config.Global.App.AppFrontendUrl)
	})
	return http_response.HttpOkResponse(f, "OK", "Agreement reopened")
}
