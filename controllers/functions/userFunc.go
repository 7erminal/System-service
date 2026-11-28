package functions

import (
	"encoding/json"
	"io"
	"strconv"

	"system_service/api"
	"system_service/internal/observability"
	"system_service/structs/responses"

	beego "github.com/beego/beego/v2/server/web"
)

func GetUserDetails(c *beego.Controller, userid int64) (resp responses.UserResponseDTO) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	observability.Logger(c.Ctx.Request.Context()).Debug("verifying user")

	request := api.NewRequest(
		host,
		"/v1/users/verify-user/"+strconv.FormatInt(userid, 10),
		api.GET)
	// request.Params["username"] = username
	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(c.Ctx.Request.Context())
	if err != nil {
		observability.Logger(c.Ctx.Request.Context()).Error("user verification failed")
		c.Data["json"] = err.Error()
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	var data responses.UserResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	return data
}
