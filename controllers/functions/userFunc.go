package functions

import (
	"encoding/json"
	"io"
	"system_service/api"
	"system_service/structs/responses"

	beego "github.com/beego/beego/v2/server/web"
)

func GetUserDetails(c *beego.Controller, userid string) (resp responses.UserResponseDTO) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	request := api.NewRequest(
		host,
		"/v1/users/verify-user/"+userid,
		api.GET)
	// request.Params["username"] = username
	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
		InternalCustomerOrigin: host,
	}
	res, err := client.SendRequestContext(c.Ctx.Request.Context())
	if err != nil {
        panic("customer service request failed")
    }
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = "Internal server error"
	}

	// data := map[string]interface{}{}
	var data responses.UserResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	return data
}

func GetShop(c *beego.Controller, shopid string) (resp responses.ShopResponse) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	request := api.NewRequest(
		host,
		"/v1/shops/"+shopid,
		api.GET)
	// request.Params["username"] = username
	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
		InternalCustomerOrigin: host,
	}
	res, err := client.SendRequestContext(c.Ctx.Request.Context())
	if err != nil {
        panic("customer service request failed")
    }
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = "Internal server error"
	}

	// data := map[string]interface{}{}
	var data responses.ShopResponse
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	return data
}
