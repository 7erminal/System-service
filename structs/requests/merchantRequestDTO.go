package requests

type MerchantRequest struct {
	MerchantName string
	MerchantCode string
	Description  string
	OperatorCode string
}

type UpdateMerchantRequest struct {
	MerchantName string
	Description  string
}
