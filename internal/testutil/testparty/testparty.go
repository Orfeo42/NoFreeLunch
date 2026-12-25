package testparty

import (
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
)

const number = "11111111115"

func Address() check.Address {
	return check.Address{Street: "Via Esempio 1", PostalCode: "00100", City: "Roma", Country: "IT"}
}

func Customer(name string) customer.Details {
	return customer.Details{Kind: customer.KindBusiness, Name: name, TaxCode: number, Address: Address()}
}

func Company(name string) company.Profile {
	return company.Profile{Name: name, VATNumber: number, Address: Address()}
}
