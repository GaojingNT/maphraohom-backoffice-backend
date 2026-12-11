package models

// Role names (tbl_roles.name).
const (
	RoleAdmin = "admin"
	RoleAgent = "agent"
)

// Report groups (tbl_products.report_group, snapshotted onto
// tbl_bill_items.report_group). Only coconut_meat counts toward an agent's
// target; coconut_water is shown separately; other is neither.
const (
	ReportGroupCoconutMeat  = "coconut_meat"
	ReportGroupCoconutWater = "coconut_water"
	ReportGroupOther        = "other"
)

// IsValidReportGroup reports whether g is one of the ReportGroup* values.
func IsValidReportGroup(g string) bool {
	switch g {
	case ReportGroupCoconutMeat, ReportGroupCoconutWater, ReportGroupOther:
		return true
	}
	return false
}

// Permission names, format resource:action[:scope] — field-level ones are
// resource.field:action. A data-scoped action is checked :any first, then
// :own (only rows the user created), else 403.
const (
	PermBillViewAny      = "bill:view:any"
	PermBillViewOwn      = "bill:view:own"
	PermBillCreate       = "bill:create"
	PermBillUpdateAny    = "bill:update:any"
	PermBillUpdateOwn    = "bill:update:own"
	PermBillDeleteAny    = "bill:delete:any"
	PermBillDeleteOwn    = "bill:delete:own"
	PermBillViewDeleted  = "bill:view_deleted"
	PermBillStoreUpdate  = "bill.store:update"
	PermBillPlatformEdit = "bill.platform:update"
	PermBillTypeUpdate   = "bill.type:update"
	PermBillCreatorFilt  = "bill.creator:filter"

	PermCustomerViewAny = "customer:view:any"
	PermCustomerViewOwn = "customer:view:own"
	PermCustomerCreate  = "customer:create"
	// PermCustomerUpdate edits a customer's details (profile photo). Admins.
	PermCustomerUpdate = "customer:update"

	PermReportView = "report:view"

	PermDashboardViewAny = "dashboard:view:any"
	PermDashboardViewOwn = "dashboard:view:own"
	PermTargetManage     = "target:manage"
	PermTargetViewOwn    = "target:view:own"

	PermStoreManage    = "store:manage"
	PermPlatformManage = "platform:manage"

	PermUserView   = "user:view"
	PermUserCreate = "user:create"
	PermUserUpdate = "user:update"
	PermUserDelete = "user:delete"

	PermProfileUpdate   = "profile:update"
	PermProfileIdentity = "profile.identity:update"
	PermProductManage   = "product:manage"

	// Stock (คลัง) and suppliers (ฝากส่ง): the warehouse, the suppliers list
	// and their monthly statements. Admin-only.
	PermStockManage = "stock:manage"
	// Choose (and see) a receipt bill's fulfillment channel, and link a
	// payment bill to the supplier month it pays for. Admin-only.
	PermBillFulfillment = "bill.fulfillment:update"
	// Approve, return or reject agents' bills; bills issued by a user with
	// this are approved straight away. Admin-only.
	PermBillApprove = "bill:approve"
	// PermDeliveryManage runs the delivery rounds: each day's list, marking
	// bills shipped, moving ship dates, and the cutoff settings. Admins.
	PermDeliveryManage = "delivery:manage"
)

// AllPermissions is every permission the app checks — the admin role gets
// all of them.
var AllPermissions = []string{
	PermBillViewAny, PermBillViewOwn, PermBillCreate,
	PermBillUpdateAny, PermBillUpdateOwn, PermBillDeleteAny, PermBillDeleteOwn,
	PermBillViewDeleted, PermBillStoreUpdate, PermBillPlatformEdit, PermBillTypeUpdate, PermBillCreatorFilt,
	PermCustomerViewAny, PermCustomerViewOwn, PermCustomerCreate, PermCustomerUpdate,
	PermReportView,
	PermDashboardViewAny, PermDashboardViewOwn, PermTargetManage, PermTargetViewOwn,
	PermStoreManage, PermPlatformManage,
	PermUserView, PermUserCreate, PermUserUpdate, PermUserDelete,
	PermProfileUpdate, PermProfileIdentity, PermProductManage,
	PermStockManage, PermBillFulfillment, PermBillApprove, PermDeliveryManage,
}

// AgentPermissions is what a newly seeded agent role gets.
var AgentPermissions = []string{
	PermBillViewOwn, PermBillCreate, PermBillUpdateOwn, PermBillDeleteOwn,
	PermCustomerViewOwn, PermCustomerCreate,
	PermDashboardViewOwn, PermTargetViewOwn,
	PermProfileUpdate,
}

// AgentRevokedPermissions are taken away from the agent role on every
// start: agents see only their own target, never the shop's totals
// (report:view — the ภาพรวมร้าน report and revenue figures).
var AgentRevokedPermissions = []string{PermReportView}

// MenuSeed is one built-in menu entry. Parent is the KeyName of the parent
// menu ("" for a top-level menu). Roles lists which seeded roles see it.
type MenuSeed struct {
	KeyName   string
	Parent    string
	Label     string
	Icon      string
	UrlPath   string
	SortOrder int
	Roles     []string
}

// MenuSeeds is the built-in menu tree. The frontend builds its navigation
// from GET /auth/profile's role.menus (filtered to the user's role).
var MenuSeeds = []MenuSeed{
	{KeyName: "bills", Label: "บิล", Icon: "receipt", UrlPath: "/bills", SortOrder: 20, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "bills.list", Parent: "bills", Label: "รายการบิล", Icon: "list", UrlPath: "/bills", SortOrder: 10, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "bills.create", Parent: "bills", Label: "สร้างบิล", Icon: "plus", UrlPath: "/create", SortOrder: 20, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "bills.deleted", Parent: "bills", Label: "บิลที่ยกเลิก", Icon: "trash", UrlPath: "/bills?deleted=only", SortOrder: 30, Roles: []string{RoleAdmin}},
	// รายงาน is one menu with two tabs: the shop overview and agent
	// performance vs target.
	{KeyName: "report", Label: "รายงาน", Icon: "chart", UrlPath: "/report", SortOrder: 30, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "report.overview", Parent: "report", Label: "ภาพรวมร้าน", Icon: "chart", UrlPath: "/report", SortOrder: 10, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "dashboard", Parent: "report", Label: "ตัวแทน · เป้า", Icon: "target", UrlPath: "/dashboard", SortOrder: 20, Roles: []string{RoleAdmin, RoleAgent}},
	// คลัง: the warehouse balance, and suppliers (ฝากส่ง) with their
	// monthly statements. Admin-only.
	{KeyName: "stock", Label: "คลัง", Icon: "warehouse", UrlPath: "/stock", SortOrder: 35, Roles: []string{RoleAdmin}},
	{KeyName: "stock.balance", Parent: "stock", Label: "คลังสินค้า", Icon: "warehouse", UrlPath: "/stock", SortOrder: 10, Roles: []string{RoleAdmin}},
	{KeyName: "stock.suppliers", Parent: "stock", Label: "ฝากส่ง", Icon: "truck", UrlPath: "/stock/suppliers", SortOrder: 20, Roles: []string{RoleAdmin}},
	{KeyName: "settings", Label: "ตั้งค่า", Icon: "settings", UrlPath: "/admin", SortOrder: 40, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "settings.profile", Parent: "settings", Label: "โปรไฟล์", Icon: "user", UrlPath: "/admin/profile", SortOrder: 10, Roles: []string{RoleAdmin, RoleAgent}},
	{KeyName: "settings.store", Parent: "settings", Label: "ร้านค้า", Icon: "store", UrlPath: "/admin/store", SortOrder: 20, Roles: []string{RoleAdmin}},
	{KeyName: "settings.platform", Parent: "settings", Label: "ช่องทางการขาย", Icon: "share", UrlPath: "/admin/platform", SortOrder: 30, Roles: []string{RoleAdmin}},
	{KeyName: "settings.agents", Parent: "settings", Label: "จัดการตัวแทน", Icon: "users", UrlPath: "/admin/agents", SortOrder: 40, Roles: []string{RoleAdmin}},
	{KeyName: "settings.products", Parent: "settings", Label: "จัดการสินค้า", Icon: "package", UrlPath: "/admin/products", SortOrder: 50, Roles: []string{RoleAdmin}},
	{KeyName: "settings.customers", Parent: "settings", Label: "จัดการลูกค้า", Icon: "users", UrlPath: "/admin/customers", SortOrder: 60, Roles: []string{RoleAdmin}},
}
