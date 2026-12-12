package dtos

type CreateCustomer struct {
	Name string `json:"name" validate:"required"`
}

type CreateCustomerAddress struct {
	Address   string `json:"address" validate:"required"`
	IsDefault bool   `json:"isDefault"`
}

// CreateCustomerShipAddress adds a ship-to address to a customer's list.
type CreateCustomerShipAddress struct {
	Address string `json:"address" validate:"required,max=255"`
}

type CreateCustomerPhone struct {
	Phone     string `json:"phone" validate:"required"`
	IsDefault bool   `json:"isDefault"`
}
