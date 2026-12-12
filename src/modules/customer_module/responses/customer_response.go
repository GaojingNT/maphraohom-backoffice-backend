package responses

import (
	"fmt"

	"maphraohom.app/maphraohom-backoffice/src/models"
)

// ImageURLBuilder turns a stored object key into a URL the client loads
// through the GET /api/v1/files/* proxy (same as store logos and slips).
var ImageURLBuilder = func(key string) string {
	return fmt.Sprintf("/api/v1/files/%s", key)
}

// ImageURL is the customer photo's URL, or "" when there is none.
func ImageURL(key string) string {
	if key == "" {
		return ""
	}
	return ImageURLBuilder(key)
}

type (
	// CustomerListItem is the shape returned by GET /customers.
	CustomerListItem struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
		Image string `json:"image"`
		// IsSupplier: also ships goods for us (ฝากส่ง).
		IsSupplier bool `json:"isSupplier"`
		// Latest extras (prefill the bill form).
		ShopBranch string `json:"shopBranch"`
		Phone2     string `json:"phone2"`
		Note       string `json:"note"`
		// Latest company billing details; taxId "" = a general customer.
		CompanyName string `json:"companyName"`
		TaxID       string `json:"taxId"`
	}

	// CustomerDetailResponse is the shape returned by GET /customers/:id.
	CustomerDetailResponse struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Phone       string `json:"phone"`
		Image       string `json:"image"`
		ShopBranch  string `json:"shopBranch"`
		Phone2      string `json:"phone2"`
		Note        string `json:"note"`
		CompanyName string `json:"companyName"`
		TaxID       string `json:"taxId"`
		CreatedAt   string `json:"createdAt"`
		UpdatedAt   string `json:"updatedAt"`
	}

	// CustomerAddressItem is the shape returned by GET /customers/:id/addresses.
	CustomerAddressItem struct {
		ID        int    `json:"id"`
		Address   string `json:"address"`
		IsDefault bool   `json:"isDefault"`
		CreatedAt string `json:"createdAt"`
		UpdatedAt string `json:"updatedAt"`
	}

	// CustomerShipAddressItem is one entry of GET /customers/:id/ship-addresses.
	CustomerShipAddressItem struct {
		ID      int    `json:"id"`
		Address string `json:"address"`
	}

	// CustomerPhoneItem is the shape returned by GET /customers/:id/phones.
	CustomerPhoneItem struct {
		ID        int    `json:"id"`
		Phone     string `json:"phone"`
		IsDefault bool   `json:"isDefault"`
		CreatedAt string `json:"createdAt"`
		UpdatedAt string `json:"updatedAt"`
	}
)

func (CustomerListItem) Collection(customers []models.Customer) []CustomerListItem {
	items := make([]CustomerListItem, 0, len(customers))
	for _, customer := range customers {
		items = append(items, CustomerListItem{
			ID:    customer.ID,
			Name:  customer.Name,
			Phone: customer.Phone,
			Image: ImageURL(customer.Image),

			IsSupplier: customer.IsSupplier,
			ShopBranch: customer.ShopBranch,
			Phone2:     customer.Phone2,
			Note:       customer.Note,

			CompanyName: customer.CompanyName,
			TaxID:       customer.TaxID,
		})
	}
	return items
}

func (response *CustomerDetailResponse) Make(customer models.Customer) *CustomerDetailResponse {
	return &CustomerDetailResponse{
		ID:          customer.ID,
		Name:        customer.Name,
		Phone:       customer.Phone,
		Image:       ImageURL(customer.Image),
		ShopBranch:  customer.ShopBranch,
		Phone2:      customer.Phone2,
		Note:        customer.Note,
		CompanyName: customer.CompanyName,
		TaxID:       customer.TaxID,
		CreatedAt:   customer.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:   customer.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func (CustomerAddressItem) Make(address models.CustomerAddress) CustomerAddressItem {
	return CustomerAddressItem{
		ID:        address.ID,
		Address:   address.Address,
		IsDefault: address.IsDefault,
		CreatedAt: address.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt: address.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func (item CustomerAddressItem) Collection(addresses []models.CustomerAddress) []CustomerAddressItem {
	items := make([]CustomerAddressItem, 0, len(addresses))
	for _, address := range addresses {
		items = append(items, item.Make(address))
	}
	return items
}

func (CustomerPhoneItem) Make(phone models.CustomerPhone) CustomerPhoneItem {
	return CustomerPhoneItem{
		ID:        phone.ID,
		Phone:     phone.Phone,
		IsDefault: phone.IsDefault,
		CreatedAt: phone.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt: phone.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func (item CustomerPhoneItem) Collection(phones []models.CustomerPhone) []CustomerPhoneItem {
	items := make([]CustomerPhoneItem, 0, len(phones))
	for _, phone := range phones {
		items = append(items, item.Make(phone))
	}
	return items
}

// ShipAddressItems lists ship-to addresses as returned (most recent first).
func ShipAddressItems(rows []models.CustomerShipAddress) []CustomerShipAddressItem {
	out := make([]CustomerShipAddressItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, CustomerShipAddressItem{ID: r.ID, Address: r.Address})
	}
	return out
}
