package database

import (
	"fmt"
	"log"
	"slices"

	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// roleSeeds are the built-in roles.
var roleSeeds = []models.Role{
	{Name: models.RoleAdmin, Label: "ผู้ดูแลระบบ", Description: "เห็นข้อมูลทั้งหมดและทำได้ทุก action"},
	{Name: models.RoleAgent, Label: "ตัวแทนขาย", Description: "ออกบิลรับเงิน เห็นเฉพาะบิล ลูกค้า และยอดของตัวเอง"},
}

// SeedRBAC makes sure the built-in roles, permissions and menus exist, run
// on every app start inside AutoMigrate. Idempotent:
//
//   - roles, permissions and menus are insert-only (matched by name /
//     key_name), so later edits to a row stick;
//   - the admin role is always linked to every permission and menu (admin
//     can do everything by definition);
//   - the agent role gets its default permissions and menus only on the
//     start that creates it, so later changes to agent's grants stick;
//   - first rollout only: while no user has a role yet, every existing user
//     becomes admin, so nobody is locked out by the new permission checks.
//
// Never deletes anything.
func SeedRBAC(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		roles := make(map[string]*models.Role, len(roleSeeds))
		createdRoles := make(map[string]bool, len(roleSeeds))
		for _, seed := range roleSeeds {
			role := models.Role{}
			res := tx.Where("name = ?", seed.Name).Limit(1).Find(&role)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				role = models.Role{Name: seed.Name, Label: seed.Label, Description: seed.Description}
				if err := tx.Omit("RoleGroups", "Permissions", "Users", "Menus").Create(&role).Error; err != nil {
					return fmt.Errorf("seed role %q: %w", seed.Name, err)
				}
				createdRoles[seed.Name] = true
				log.Printf("[RBAC] Created role %q", seed.Name)
			}
			roles[seed.Name] = &role
		}

		permissions := make(map[string]models.Permission, len(models.AllPermissions))
		for _, name := range models.AllPermissions {
			permission := models.Permission{}
			res := tx.Where("name = ?", name).Limit(1).Find(&permission)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				permission = models.Permission{Name: name}
				if err := tx.Omit("Roles", "GroupPermission", "Menu").Create(&permission).Error; err != nil {
					return fmt.Errorf("seed permission %q: %w", name, err)
				}
			}
			permissions[name] = permission
		}

		menus := make(map[string]models.Menu, len(models.MenuSeeds))
		for _, seed := range models.MenuSeeds {
			menu := models.Menu{}
			res := tx.Where("key_name = ?", seed.KeyName).Limit(1).Find(&menu)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				menu = models.Menu{
					Name:      seed.KeyName,
					KeyName:   seed.KeyName,
					Label:     seed.Label,
					Icon:      seed.Icon,
					UrlPath:   seed.UrlPath,
					IsActive:  true,
					SortOrder: seed.SortOrder,
				}
				if seed.Parent != "" {
					parent, ok := menus[seed.Parent]
					if !ok {
						return fmt.Errorf("seed menu %q: parent %q must be seeded before it", seed.KeyName, seed.Parent)
					}
					menu.ParentID = &parent.ID
				}
				if err := tx.Omit("Parent", "SubMenus", "Permissions", "CreatedBy", "UpdatedBy").Create(&menu).Error; err != nil {
					return fmt.Errorf("seed menu %q: %w", seed.KeyName, err)
				}
			}
			menus[seed.KeyName] = menu
		}

		// Admin: everything, every start.
		admin := roles[models.RoleAdmin]
		if err := linkRole(tx, admin, models.AllPermissions, permissions, allMenuKeys(), menus); err != nil {
			return err
		}

		// Agent: defaults only when the role was just created.
		if createdRoles[models.RoleAgent] {
			agentMenus := make([]string, 0)
			for _, seed := range models.MenuSeeds {
				if slices.Contains(seed.Roles, models.RoleAgent) {
					agentMenus = append(agentMenus, seed.KeyName)
				}
			}
			if err := linkRole(tx, roles[models.RoleAgent], models.AgentPermissions, permissions, agentMenus, menus); err != nil {
				return err
			}
		}

		// Agent: permissions agents must not have, even on a role seeded
		// before they were dropped from AgentPermissions.
		if agent, ok := roles[models.RoleAgent]; ok && agent != nil {
			if err := tx.Exec(`
				DELETE FROM tbl_roles_permissions
				WHERE role_id = ? AND permission_id IN (SELECT id FROM tbl_permissions WHERE name IN ?)
			`, agent.ID, models.AgentRevokedPermissions).Error; err != nil {
				return fmt.Errorf("revoke agent permissions: %w", err)
			}
		}

		// First rollout: nobody has a role yet → everyone is admin.
		var withRole int64
		if err := tx.Model(&models.User{}).Where("role_id IS NOT NULL").Count(&withRole).Error; err != nil {
			return err
		}
		if withRole == 0 {
			res := tx.Model(&models.User{}).Where("role_id IS NULL").Update("role_id", admin.ID)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				log.Printf("[RBAC] First rollout: assigned role admin to %d existing user(s)", res.RowsAffected)
			}
		}

		return nil
	})
}

func allMenuKeys() []string {
	keys := make([]string, 0, len(models.MenuSeeds))
	for _, seed := range models.MenuSeeds {
		keys = append(keys, seed.KeyName)
	}
	return keys
}

// linkRole appends the named permissions and menus to role (insert-only —
// GORM's many2many Append skips links that already exist).
func linkRole(tx *gorm.DB, role *models.Role, permissionNames []string, permissions map[string]models.Permission, menuKeys []string, menus map[string]models.Menu) error {
	grant := make([]models.Permission, 0, len(permissionNames))
	for _, name := range permissionNames {
		grant = append(grant, permissions[name])
	}
	if len(grant) > 0 {
		if err := tx.Model(role).Omit("Permissions.*").Association("Permissions").Append(grant); err != nil {
			return fmt.Errorf("link permissions to role %q: %w", role.Name, err)
		}
	}

	show := make([]models.Menu, 0, len(menuKeys))
	for _, key := range menuKeys {
		show = append(show, menus[key])
	}
	if len(show) > 0 {
		if err := tx.Model(role).Omit("Menus.*").Association("Menus").Append(show); err != nil {
			return fmt.Errorf("link menus to role %q: %w", role.Name, err)
		}
	}
	return nil
}

// BackfillReportGroupSQL classifies products and bill items that don't have
// a report group yet (run on every start; only touches NULL/” rows, so it
// is a no-op once everything is classified — the app sets report_group on
// every new product and bill item itself).
//
//   - products: น้ำมะพร้าว (bill_scope all) → coconut_water, any other
//     bill_scope all product → coconut_meat, payment-only → other;
//   - bill items: copied from their product.
//
// Same statements as database/migrations/000008_agent_role.up.sql.
const BackfillReportGroupSQL = `
UPDATE tbl_products SET report_group = CASE
		WHEN bill_scope = 'all' AND btrim(name) = 'น้ำมะพร้าว' THEN 'coconut_water'
		WHEN bill_scope = 'all' THEN 'coconut_meat'
		ELSE 'other'
	END
WHERE report_group IS NULL OR report_group = '';

UPDATE tbl_bill_items bi SET report_group = p.report_group
FROM tbl_products p
WHERE p.id = bi.product_id AND (bi.report_group IS NULL OR bi.report_group = '');
`
