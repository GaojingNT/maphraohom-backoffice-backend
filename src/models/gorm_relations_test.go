package models

import (
	"reflect"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

// Every model that points at users with foreignKey:CreatedBy (Bill.Creator)
// must stay a belongs-to relation on its own created_by column. A field
// named CreatedBy on User once flipped it to "has one" (users.created_by ->
// bills.id), which AutoMigrate turned into a bogus foreign key and which
// made the bill's creator never load.
func TestBillCreatorIsBelongsTo(t *testing.T) {
	s, err := schema.Parse(&Bill{}, &sync.Map{}, schema.NamingStrategy{TablePrefix: "tbl_"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Creator", "Deleter"} {
		rel := s.Relationships.Relations[name]
		if rel == nil {
			t.Fatalf("Bill.%s relation missing", name)
		}
		if rel.Type != schema.BelongsTo {
			t.Errorf("Bill.%s is %s, want belongs_to (users must not have a field it can match as the foreign key)", name, rel.Type)
		}
	}
}

func TestUserCreatedByUserIsSelfReference(t *testing.T) {
	s, err := schema.Parse(&User{}, &sync.Map{}, schema.NamingStrategy{TablePrefix: "tbl_"})
	if err != nil {
		t.Fatal(err)
	}
	rel := s.Relationships.Relations["CreatedByUser"]
	if rel == nil || rel.Type != schema.BelongsTo {
		t.Fatalf("User.CreatedByUser = %+v, want belongs_to", rel)
	}
	if got := rel.References[0].ForeignKey.DBName; got != "created_by" {
		t.Errorf("foreign key column = %s, want created_by", got)
	}
	if _, ok := reflect.TypeOf(User{}).FieldByName("CreatedBy"); ok {
		t.Error("User must not have a field named CreatedBy (see the test above)")
	}
}

// Relations added later must stay belongs-to as well — each foreignKey tag
// must not name a field that also exists on the related model.
func TestOtherBelongsToRelations(t *testing.T) {
	cases := []struct {
		model any
		name  string
		fk    string
	}{
		{&Bill{}, "FulfillmentSupplier", "fulfillment_supplier_id"},
		{&StockMovement{}, "Creator", "created_by"},
		{&StockMovement{}, "Product", "product_id"},
		{&AgentTarget{}, "User", "user_id"},
		{&Bill{}, "Approver", "approved_by"},
		{&BillApprovalEvent{}, "Actor", "actor_id"},
		{&BillApprovalEvent{}, "Bill", "bill_id"},
	}
	for _, c := range cases {
		s, err := schema.Parse(c.model, &sync.Map{}, schema.NamingStrategy{TablePrefix: "tbl_"})
		if err != nil {
			t.Fatal(err)
		}
		rel := s.Relationships.Relations[c.name]
		if rel == nil {
			t.Fatalf("%s.%s relation missing", s.Name, c.name)
		}
		if rel.Type != schema.BelongsTo || rel.References[0].ForeignKey.DBName != c.fk {
			t.Errorf("%s.%s = %s on %s, want belongs_to on %s", s.Name, c.name, rel.Type, rel.References[0].ForeignKey.DBName, c.fk)
		}
	}
}

func TestBillApprovalEventsIsHasMany(t *testing.T) {
	s, err := schema.Parse(&Bill{}, &sync.Map{}, schema.NamingStrategy{TablePrefix: "tbl_"})
	if err != nil {
		t.Fatal(err)
	}
	rel := s.Relationships.Relations["ApprovalEvents"]
	if rel == nil || rel.Type != schema.HasMany || rel.References[0].ForeignKey.DBName != "bill_id" {
		t.Fatalf("Bill.ApprovalEvents = %+v, want has_many on bill_id", rel)
	}
}
