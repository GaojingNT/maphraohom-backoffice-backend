// Package access resolves what the logged-in user may do: their role's
// permissions and, for single-store users (agents), the store they belong
// to. middlewares.Can loads it once per request; handlers read it with
// FromCtx.
package access

import (
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

const localsKey = "access"

// Access is the logged-in user's resolved permissions.
type Access struct {
	UserID int
	Role   string
	// StoreID is the user's store when they belong to exactly one
	// (tbl_user_stores) — the store an agent's bills are issued for.
	StoreID *int
	// AgreementPending: an agent who hasn't accepted the current agent
	// agreement yet. middlewares.Can refuses their requests (AGR-1001)
	// except on the onboarding routes (middlewares.CanOnboarding).
	AgreementPending bool
	perms            map[string]bool
}

// New builds an Access directly — for tests and callers that already know
// the grants.
func New(userID int, role string, storeID *int, permissions ...string) *Access {
	perms := make(map[string]bool, len(permissions))
	for _, p := range permissions {
		perms[p] = true
	}
	return &Access{UserID: userID, Role: role, StoreID: storeID, perms: perms}
}

// Load reads the user's role permissions and stores from the database.
// Returns gorm.ErrRecordNotFound when the user doesn't exist (or was
// soft-deleted) and ErrInactive when they've been deactivated.
func Load(db *gorm.DB, userID int) (*Access, error) {
	var user models.User
	if err := db.
		Preload("Role.Permissions").
		Preload("Stores", func(db *gorm.DB) *gorm.DB { return db.Order("tbl_stores.id") }).
		First(&user, userID).Error; err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, ErrInactive
	}

	a := &Access{UserID: user.ID, perms: map[string]bool{}}
	if user.Role != nil {
		a.Role = user.Role.Name
		for _, p := range user.Role.Permissions {
			a.perms[p.Name] = true
		}
	}
	if len(user.Stores) == 1 {
		id := user.Stores[0].ID
		a.StoreID = &id
	}
	pending, err := models.AgreementRequired(db, user.ID, a.Role)
	if err != nil {
		return nil, err
	}
	a.AgreementPending = pending
	return a, nil
}

// Can reports whether the user has permission p.
func (a *Access) Can(p string) bool {
	return a != nil && a.perms[p]
}

// CanAny reports whether the user has at least one of perms.
func (a *Access) CanAny(perms ...string) bool {
	for _, p := range perms {
		if a.Can(p) {
			return true
		}
	}
	return false
}

// Permissions lists the granted permission names (unordered).
func (a *Access) Permissions() []string {
	out := make([]string, 0, len(a.perms))
	for p := range a.perms {
		out = append(out, p)
	}
	return out
}

// Owner resolves a data-scoped action: with anyPerm it returns (nil, true)
// — every row; with only ownPerm it returns (&userID, true) — rows the
// user created; with neither it returns (nil, false) — forbidden.
func (a *Access) Owner(anyPerm, ownPerm string) (*int, bool) {
	if a.Can(anyPerm) {
		return nil, true
	}
	if a.Can(ownPerm) {
		id := a.UserID
		return &id, true
	}
	return nil, false
}

// Set stores a on the request.
func Set(c *fiber.Ctx, a *Access) { c.Locals(localsKey, a) }

// FromCtx returns the Access middlewares.Can loaded for this request, or
// nil when the route isn't behind it.
func FromCtx(c *fiber.Ctx) *Access {
	a, _ := c.Locals(localsKey).(*Access)
	return a
}
