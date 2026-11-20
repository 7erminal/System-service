package responses

import (
	"time"
)

type ThemePersonalConfigData struct {
	ThemeConfigCode string
	ThemeProperties string
	ShowBanner      bool
	BannerImages    string
	BorderRadius    float64
	DateCreated     time.Time
	DateModified    time.Time
	CreatedBy       string
	ModifiedBy      string
	Active          int
}

type ThemeConfigData struct {
	ThemeConfigCode string
	ThemeProperties string
	DateCreated     time.Time
	DateModified    time.Time
	CreatedBy       string
	ModifiedBy      string
	Active          int
}

type ThemePersonalResponseData struct {
	ThemeId      string
	ThemeCode    string
	ThemeName    string
	DateCreated  time.Time
	DateModified time.Time
	CreatedBy    string
	ModifiedBy   string
	ThemeConfig  []ThemePersonalConfigData
}

type ThemeResponseData struct {
	ThemeId      string
	ThemeCode    string
	ThemeName    string
	DateCreated  time.Time
	DateModified time.Time
	CreatedBy    string
	ModifiedBy   string
	ThemeConfig  []ThemeConfigData
}

type ThemeResponse struct {
	StatusCode    int
	StatusMessage string
	Result        *ThemeResponseData
}

type ThemeResponseList struct {
	StatusCode    int
	StatusMessage string
	Result        []ThemeResponseData
}

type ApplicationResponseData struct {
	ApplicationId    string
	ApplicationCode  string
	ApplicationName  string
	ApplicationLogo  string
	ThemeColors      string
	DefaultFontsize  string
	ApplicationImage string
	DateCreated      time.Time
	DateModified     time.Time
	Active           int
	Theme            *ThemePersonalResponseData
	Shops            []ApplicationShopResponseData
}

type ApplicationShopResponseData struct {
	ApplicationShopId   string
	ApplicationId       string
	ApplicationCode     string
	ApplicationName     string
	ApplicationLogo     string
	ShopId              string
	ShopName            string
	ShopDescription     string
	ShopAssistantName   string
	ShopAssistantNumber string
	PhoneNumber         string
	Email               string
	Image               string
	ShopLocation        string
	ShowBanner          bool
	BannerImages        string
	BorderRadius        string
	BaseUrl             string
	ThemeColors         string
	DefaultFontsize     string
	ApplicationImage    string
	DateCreated         time.Time
	DateModified        time.Time
	CreatedBy           string
	ModifiedBy          string
	Active              int
}

type ApplicationShopFullResponseData struct {
	ApplicationShopId string
	Application       ApplicationResponseData
	ShopId            string
}

type ApplicationShopsResponse struct {
	StatusCode    int
	StatusMessage string
	Result        []ApplicationShopResponseData
}

type ApplicationResponse struct {
	StatusCode    int
	StatusMessage string
	Result        *ApplicationResponseData
}

type ApplicationsData struct {
	Data  *[]ApplicationResponseData
	Count int
}

type ApplicationsResponse struct {
	StatusCode    int
	StatusMessage string
	Result        ApplicationsData
}

type ApplicationThemesResponseData struct {
	Application ApplicationResponseData
	Theme       ThemeResponseData
}

type ApplicationThemesResponse struct {
	StatusCode    int
	StatusMessage string
	Result        ApplicationThemesResponseData
}

type SystemImageResponseDTO struct {
	StatusCode int
	Result     string
	StatusDesc string
}

type ShopResponse struct {
	StatusCode int
	StatusDesc string
	Result     ShopResp
}

type ShopBranchResp struct {
	ShopBranch BranchResp
	ShopId     string
	BranchId   string
}

type ShopResp struct {
	ShopId              string
	ShopName            string
	ShopDescription     string
	ShopAssistantName   string
	ShopAssistantNumber string
	PhoneNumber         string
	Email               string
	Image               string
	ShopLocation        string
	DateCreated         time.Time
	DateModified        time.Time
	CreatedBy           string
	ModifiedBy          string
	Active              int
	ShopBranches        []ShopBranchResp
}

type BranchResp struct {
	BranchId     string
	BranchName   string
	Description  string
	Location     string
	Country      *CountryResp
	Active       int
	DateCreated  time.Time
	DateModified time.Time
	CreatedBy    string
	ModifiedBy   string
}

type CountryResp struct {
	CountryId    string
	CountryName  string
	CountryCode  string
	Active       int
	DateCreated  time.Time
	DateModified time.Time
	CreatedBy    string
	ModifiedBy   string
}
