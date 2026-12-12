package customer_module

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/pkg/database/paginator"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/customer_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/customer_module/responses"
)

func (s Service) GetCustomers(ctx context.Context, paginate *paginator.Pagination) (*paginator.Pagination, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetCustomersService", trace.WithAttributes(attribute.String("service", "GetCustomers")))

	result, err := s.customerRepository().GetCustomerPaginate(ctx, paginate)

	if result != nil && result.Data != nil {
		result.Data = responses.CustomerListItem{}.Collection(result.Data.([]models.Customer))
	}

	s.tracer.TraceEnd(childSpan)

	return result, err
}

// Every customer read/write below takes owner — the data scope the
// controller resolved from customer:view:any|own (nil = every customer,
// else only customers that user created). A customer outside it is
// ErrRecordNotFound.

func (s Service) GetCustomer(ctx context.Context, id int, owner *int) (*responses.CustomerDetailResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetCustomerService", trace.WithAttributes(attribute.String("service", "GetCustomer")))

	customer, err := s.customerRepository().GetCustomerByID(ctx, id, owner)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return new(responses.CustomerDetailResponse).Make(customer), nil
}

func (s Service) GetCustomerAddresses(ctx context.Context, customerID int, owner *int) ([]responses.CustomerAddressItem, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetCustomerAddressesService", trace.WithAttributes(attribute.String("service", "GetCustomerAddresses")))

	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		s.tracer.TraceEnd(childSpan)
		return nil, err
	}
	addresses, err := s.customerRepository().GetCustomerAddresses(ctx, customerID)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return responses.CustomerAddressItem{}.Collection(addresses), nil
}

// GetCustomerShipAddresses lists where a visible customer's goods were sent
// (other than the bill address), most recent first, at most 20.
func (s Service) GetCustomerShipAddresses(ctx context.Context, customerID int, owner *int) ([]responses.CustomerShipAddressItem, error) {
	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		return nil, err
	}
	rows, err := s.customerRepository().GetCustomerShipAddresses(ctx, customerID)
	if err != nil {
		return nil, err
	}
	return responses.ShipAddressItems(rows), nil
}

func (s Service) GetCustomerPhones(ctx context.Context, customerID int, owner *int) ([]responses.CustomerPhoneItem, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetCustomerPhonesService", trace.WithAttributes(attribute.String("service", "GetCustomerPhones")))

	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		s.tracer.TraceEnd(childSpan)
		return nil, err
	}
	phones, err := s.customerRepository().GetCustomerPhones(ctx, customerID)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return responses.CustomerPhoneItem{}.Collection(phones), nil
}

// CreateCustomer creates a customer owned by createdBy.
func (s Service) CreateCustomer(ctx context.Context, dto *dtos.CreateCustomer, createdBy int) (*responses.CustomerDetailResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "CreateCustomerService", trace.WithAttributes(attribute.String("service", "CreateCustomer")))

	customer, err := s.customerRepository().CreateCustomer(ctx, dto.Name, &createdBy)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return new(responses.CustomerDetailResponse).Make(customer), nil
}

func (s Service) CreateCustomerAddress(ctx context.Context, customerID int, dto *dtos.CreateCustomerAddress, owner *int) (*responses.CustomerAddressItem, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "CreateCustomerAddressService", trace.WithAttributes(attribute.String("service", "CreateCustomerAddress")))

	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		s.tracer.TraceEnd(childSpan)
		return nil, err
	}
	address, err := s.customerRepository().CreateCustomerAddress(ctx, customerID, dto.Address, dto.IsDefault)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	item := responses.CustomerAddressItem{}.Make(address)
	return &item, nil
}

func (s Service) CreateCustomerPhone(ctx context.Context, customerID int, dto *dtos.CreateCustomerPhone, owner *int) (*responses.CustomerPhoneItem, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "CreateCustomerPhoneService", trace.WithAttributes(attribute.String("service", "CreateCustomerPhone")))

	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		s.tracer.TraceEnd(childSpan)
		return nil, err
	}
	phone, err := s.customerRepository().CreateCustomerPhone(ctx, customerID, dto.Phone, dto.IsDefault)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	item := responses.CustomerPhoneItem{}.Make(phone)
	return &item, nil
}

// CreateCustomerShipAddress adds a ship-to address to a visible customer.
func (s Service) CreateCustomerShipAddress(ctx context.Context, customerID int, address string, owner *int) (*responses.CustomerShipAddressItem, error) {
	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		return nil, err
	}
	row, err := s.customerRepository().CreateCustomerShipAddress(ctx, customerID, address)
	if err != nil {
		return nil, err
	}
	return &responses.CustomerShipAddressItem{ID: row.ID, Address: row.Address}, nil
}

// DeleteCustomerShipAddress removes a saved ship-to address of a visible customer.
func (s Service) DeleteCustomerShipAddress(ctx context.Context, customerID, id int, owner *int) error {
	if err := s.customerRepository().CustomerVisible(ctx, customerID, owner); err != nil {
		return err
	}
	return s.customerRepository().DeleteCustomerShipAddress(ctx, customerID, id)
}
