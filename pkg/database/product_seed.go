package database

import (
	"log"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// BackfillLitersSQL sets the litres per bottle of the coconut-water product
// (น้ำมะพร้าว = 1 litre) and copies each product's litres onto the bill items
// that don't have a snapshot yet, so past months can be totalled in litres.
// Only touches NULL values, so it's a no-op once filled (and never undoes
// an admin's later edit). Same statements as migration 000009.
const BackfillLitersSQL = `
UPDATE tbl_products SET liters_per_unit = 1
WHERE liters_per_unit IS NULL AND report_group = 'coconut_water' AND btrim(name) = 'น้ำมะพร้าว';

UPDATE tbl_bill_items bi SET liters_per_unit = p.liters_per_unit
FROM tbl_products p
WHERE p.id = bi.product_id AND bi.liters_per_unit IS NULL AND p.liters_per_unit IS NOT NULL;
`

// RelaxTargetAmountSQL lets the retired baht column tbl_agent_targets
// .target_amount stay empty: targets are in kilograms now (target_kg), and
// that column used to be NOT NULL. The column itself isn't dropped here —
// see database/migrations/000009 for the optional manual drop.
const RelaxTargetAmountSQL = `
DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'tbl_agent_targets' AND column_name = 'target_amount'
	) THEN
		ALTER TABLE tbl_agent_targets ALTER COLUMN target_amount DROP NOT NULL;
	END IF;
END $$;
`

// SeedProducts makes sure the built-in products added after the first
// catalog exist: น้ำมะพร้าว 250 ml (a 0.25-litre bottle of coconut water).
// Insert-only and idempotent — matched by name including soft-deleted rows,
// so retiring (deleting) it sticks, and an admin's later edits are never
// overwritten. Never touches bills.
func SeedProducts(db *gorm.DB) {
	seeds := []models.Product{
		{
			Name:          "น้ำมะพร้าว 250 ml",
			Unit:          "ขวด",
			BillScope:     models.ProductScopeAll,
			ReportGroup:   models.ReportGroupCoconutWater,
			LitersPerUnit: ptrDecimal(decimal.RequireFromString("0.25")),
		},
	}
	for _, seed := range seeds {
		var count int64
		if err := db.Unscoped().Model(&models.Product{}).Where("lower(name) = lower(?)", seed.Name).Count(&count).Error; err != nil {
			log.Fatalf("[Seed] product %q: %v", seed.Name, err)
		}
		if count > 0 {
			continue
		}
		if err := db.Create(&seed).Error; err != nil {
			log.Fatalf("[Seed] product %q: %v", seed.Name, err)
		}
		log.Printf("[Seed] Product: #%d %s", seed.ID, seed.Name)
	}
}

func ptrDecimal(d decimal.Decimal) *decimal.Decimal { return &d }
