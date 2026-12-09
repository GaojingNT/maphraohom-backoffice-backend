package responses

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"maphraohom.app/maphraohom-backoffice/src/models"
)

func makeJSON(t *testing.T, bill models.Bill) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(new(BillDetailResponse).Make(bill))
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	return out
}

// Unknown audit fields must be sent as JSON null — present, not omitted,
// and never a zero time ("0001-01-01…").
func TestBillDetailResponse_AuditFieldsNullWhenUnset(t *testing.T) {
	out := makeJSON(t, models.Bill{})

	for _, key := range []string{"createdBy", "editedAt", "slipUploadedAt"} {
		v, ok := out[key]
		if !ok {
			t.Errorf("%s missing from response", key)
			continue
		}
		if string(v) != "null" {
			t.Errorf("%s = %s, want null", key, v)
		}
	}
}

func TestBillDetailResponse_AuditFieldsSet(t *testing.T) {
	edited := time.Date(2026, 9, 26, 3, 2, 0, 0, time.UTC)
	uploaded := time.Date(2026, 9, 26, 7, 32, 0, 0, time.UTC)
	creatorID := 1
	out := makeJSON(t, models.Bill{
		CreatedBy: &creatorID,
		Creator: &models.User{
			BaseModel: models.BaseModel{ID: 1},
			Email:     "owner@example.com",
			FirstName: "สมชาย",
			LastName:  "ใจดี",
			Signature: "users/signatures/x.png",
		},
		EditedAt:       &edited,
		SlipUploadedAt: &uploaded,
	})

	if got := string(out["createdBy"]); got != `{"id":1,"firstName":"สมชาย","lastName":"ใจดี"}` {
		t.Errorf("createdBy = %s", got)
	}
	if strings.Contains(string(out["createdBy"]), "@") || strings.Contains(string(out["createdBy"]), "signature") {
		t.Errorf("createdBy leaks email/signature: %s", out["createdBy"])
	}
	if got := string(out["editedAt"]); got != `"2026-09-26T03:02:00Z"` {
		t.Errorf("editedAt = %s", got)
	}
	if got := string(out["slipUploadedAt"]); got != `"2026-09-26T07:32:00Z"` {
		t.Errorf("slipUploadedAt = %s", got)
	}
}

// slips is always an array (never null), in the order loaded, with
// ready-to-use URLs; slipUrl stays the first one's for older clients.
func TestBillDetailResponse_Slips(t *testing.T) {
	if got := string(makeJSON(t, models.Bill{})["slips"]); got != "[]" {
		t.Errorf("slips with none = %s, want []", got)
	}

	uploaded := time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC)
	first := "slip/a.png"
	out := makeJSON(t, models.Bill{
		Slip: &first,
		Slips: []models.BillSlip{
			{BaseModel: models.BaseModel{ID: 4, BaseTimestampModel: models.BaseTimestampModel{CreatedAt: uploaded}}, ObjectKey: "slip/a.png"},
			{BaseModel: models.BaseModel{ID: 9, BaseTimestampModel: models.BaseTimestampModel{CreatedAt: uploaded}}, ObjectKey: "slip/b.png"},
		},
	})

	want := `[{"id":4,"url":"/api/v1/files/slip/a.png","uploadedAt":"2026-10-03T09:00:00Z"},{"id":9,"url":"/api/v1/files/slip/b.png","uploadedAt":"2026-10-03T09:00:00Z"}]`
	if got := string(out["slips"]); got != want {
		t.Errorf("slips = %s, want %s", got, want)
	}
	if got := string(out["slipUrl"]); got != `"/api/v1/files/slip/a.png"` {
		t.Errorf("slipUrl = %s", got)
	}
}

// platformTypeId/platformType are JSON null for a bill without a platform,
// and carry the platform with a ready-to-use logo URL otherwise.
func TestBillDetailResponse_PlatformType(t *testing.T) {
	out := makeJSON(t, models.Bill{})
	for _, key := range []string{"platformTypeId", "platformType"} {
		if got := string(out[key]); got != "null" {
			t.Errorf("%s with none = %s, want null", key, got)
		}
	}

	platformID := 4
	out = makeJSON(t, models.Bill{
		PlatformTypeID: &platformID,
		PlatformType: &models.PlatformType{
			BaseModel: models.BaseModel{ID: 4},
			Code:      "shopee",
			Name:      "Shopee",
			Logo:      "platform-types/shopee.png",
		},
	})
	if got := string(out["platformTypeId"]); got != "4" {
		t.Errorf("platformTypeId = %s", got)
	}
	want := `{"id":4,"code":"shopee","name":"Shopee","logoUrl":"/api/v1/files/platform-types/shopee.png"}`
	if got := string(out["platformType"]); got != want {
		t.Errorf("platformType = %s, want %s", got, want)
	}
}

func TestBillListItem_PlatformType(t *testing.T) {
	items := BillListItem{}.Collection([]models.Bill{
		{},
		{PlatformType: &models.PlatformType{BaseModel: models.BaseModel{ID: 1}, Code: "facebook", Name: "Facebook"}},
	})
	if items[0].PlatformType != nil {
		t.Errorf("bill without platform: platformType = %+v, want nil", items[0].PlatformType)
	}
	if p := items[1].PlatformType; p == nil || p.Code != "facebook" || p.LogoURL != "" {
		t.Errorf("platformType = %+v", p)
	}
}

// An agent's bill carries both receipt signers; their signatures are ready
// URLs, and the createdBy summary still never includes a signature.
func TestBillDetailResponse_AgentReceiptSigners(t *testing.T) {
	admin := &models.User{BaseModel: models.BaseModel{ID: 1}, FirstName: "แอดมิน", LastName: "ผู้อนุมัติ", Signature: "user/signature/admin.png"}
	agent := &models.User{
		BaseModel:     models.BaseModel{ID: 7},
		FirstName:     "ตัวแทน",
		LastName:      "ขายดี",
		Signature:     "user/signature/agent.png",
		Role:          &models.Role{Name: models.RoleAgent},
		CreatedByUser: admin,
	}
	agentID := 7
	out := makeJSON(t, models.Bill{CreatedBy: &agentID, Creator: agent})

	var signer, authorizer BillSignerResponse
	if err := json.Unmarshal(out["agentSigner"], &signer); err != nil {
		t.Fatalf("agentSigner: %v (%s)", err, out["agentSigner"])
	}
	if err := json.Unmarshal(out["authorizer"], &authorizer); err != nil {
		t.Fatalf("authorizer: %v (%s)", err, out["authorizer"])
	}
	if signer.Name != "ตัวแทน ขายดี" || signer.Signature != "/api/v1/files/user/signature/agent.png" {
		t.Errorf("agentSigner = %+v", signer)
	}
	if authorizer.Name != "แอดมิน ผู้อนุมัติ" || authorizer.Signature != "/api/v1/files/user/signature/admin.png" {
		t.Errorf("authorizer = %+v", authorizer)
	}
	if strings.Contains(string(out["createdBy"]), "signature") {
		t.Errorf("createdBy leaks the signature: %s", out["createdBy"])
	}
}

// Unknown creator (an agent created before it was recorded): the agent
// signs, the authorised signatory is null so the footer leaves it blank.
func TestBillDetailResponse_AgentWithoutRecordedCreator(t *testing.T) {
	agent := &models.User{BaseModel: models.BaseModel{ID: 7}, FirstName: "ตัวแทน", Role: &models.Role{Name: models.RoleAgent}}
	out := makeJSON(t, models.Bill{Creator: agent})
	if string(out["agentSigner"]) == "null" {
		t.Error("agentSigner should be set")
	}
	if string(out["authorizer"]) != "null" {
		t.Errorf("authorizer = %s, want null", out["authorizer"])
	}
	// No signature uploaded → empty URL, not a broken "/files/" link.
	if !strings.Contains(string(out["agentSigner"]), `"signature":""`) {
		t.Errorf("agentSigner = %s", out["agentSigner"])
	}
}

// Bills issued by anyone but an agent print the footer as before.
func TestBillDetailResponse_NoSignersForAdminBill(t *testing.T) {
	admin := &models.User{BaseModel: models.BaseModel{ID: 1}, FirstName: "แอดมิน", Role: &models.Role{Name: models.RoleAdmin}}
	out := makeJSON(t, models.Bill{Creator: admin})
	if string(out["agentSigner"]) != "null" || string(out["authorizer"]) != "null" {
		t.Errorf("admin bill signers = %s / %s, want null", out["agentSigner"], out["authorizer"])
	}
	out = makeJSON(t, models.Bill{})
	if string(out["agentSigner"]) != "null" || string(out["authorizer"]) != "null" {
		t.Errorf("bill without creator signers = %s / %s, want null", out["agentSigner"], out["authorizer"])
	}
}
