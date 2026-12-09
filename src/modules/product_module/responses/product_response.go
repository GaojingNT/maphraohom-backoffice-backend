package responses

import (
	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// ProductListItem is one product (GET /products, and the single-product
// endpoints).
type ProductListItem struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	BillScope string `json:"billScope"`
	// ReportGroup is coconut_meat, coconut_water or other — which part of
	// an agent's dashboard the product's sales land in.
	ReportGroup string `json:"reportGroup"`
	// LitersPerUnit is the litres in one unit (null when not measured in
	// litres) — used to total coconut water in litres.
	LitersPerUnit *decimal.Decimal `json:"litersPerUnit"`
}

func (ProductListItem) Make(product models.Product) ProductListItem {
	group := product.ReportGroup
	if group == "" {
		group = models.ReportGroupOther
	}
	return ProductListItem{
		ID:            product.ID,
		Name:          product.Name,
		Unit:          product.Unit,
		BillScope:     product.BillScope,
		ReportGroup:   group,
		LitersPerUnit: product.LitersPerUnit,
	}
}

func (ProductListItem) Collection(products []models.Product) []ProductListItem {
	items := make([]ProductListItem, 0, len(products))
	for _, product := range products {
		items = append(items, ProductListItem{}.Make(product))
	}
	return items
}
