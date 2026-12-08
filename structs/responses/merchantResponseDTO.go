package responses

import "time"

type Merchants struct {
	MerchantId              string
	MerchantName            string
	MerchantCode            string
	MerchantReferenceNumber string
	Description             string
	Operator                string
	DateCreated             time.Time
	Active                  int
}

type MerchantResponseDTO struct {
	StatusCode    int
	Result        *Merchants
	StatusMessage string
}

type MerchantsResponseDTO struct {
	StatusCode    int
	Result        []*Merchants
	StatusMessage string
}
