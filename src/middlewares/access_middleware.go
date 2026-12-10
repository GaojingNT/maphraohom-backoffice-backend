package middlewares

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Can loads the logged-in user's access (role permissions + store) once per
// request and lets the request through when they hold at least one of
// perms — no perms means "any logged-in, active user". Must run after
// JwtAuthProtected. Handlers read the loaded access with access.FromCtx.
func (m *Middleware) Can(perms ...string) func(*fiber.Ctx) error {
	return m.can(false, perms)
}

// CanOnboarding is Can for the few routes an agent may use before
// accepting the agent agreement (the agreement form itself and its
// documents). Every other route refuses them with AGR-1001.
func (m *Middleware) CanOnboarding(perms ...string) func(*fiber.Ctx) error {
	return m.can(true, perms)
}

func (m *Middleware) can(allowPending bool, perms []string) func(*fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		a := access.FromCtx(c)
		if a == nil {
			authUser, ok := c.Locals("authUser").(*models.User)
			if !ok || authUser == nil {
				return exception.HttpErrorResponseMapping(c, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
			}

			loaded, err := access.Load(m.db, authUser.ID)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, access.ErrInactive) {
					return exception.HttpErrorResponseMapping(c, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
				}
				exception.SqlErrorMessage = err.Error()
				return exception.HttpErrorResponseMapping(c, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
			}
			access.Set(c, loaded)
			a = loaded
		}

		if a.AgreementPending && !allowPending {
			return exception.HttpErrorResponseMapping(c, fiber.StatusForbidden, exception.AgreementRequiredResponseError, exception.ErrAgreementRequired)
		}

		if len(perms) > 0 && !a.CanAny(perms...) {
			return exception.HttpErrorResponseMapping(c, fiber.StatusForbidden, exception.ForbiddenResponseError, exception.ErrForbidden)
		}

		return c.Next()
	}
}
