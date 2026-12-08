package controllers

import (
	"encoding/json"
	"errors"
	"strings"
	"system_service/internal/observability"
	"system_service/models"
	"system_service/structs/requests"
	"system_service/structs/responses"
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

// MerchantsController operations for Merchants
type MerchantsController struct {
	beego.Controller
}

// URLMapping ...
func (c *MerchantsController) URLMapping() {
	c.Mapping("Post", c.Post)
	c.Mapping("GetOne", c.GetOne)
	c.Mapping("GetAll", c.GetAll)
	c.Mapping("Put", c.Put)
	c.Mapping("Delete", c.Delete)
}

// Post ...
// @Title Post
// @Description create Merchants
// @Param	body		body 	requests.MerchantRequest	true		"body for Merchants content"
// @Success 201 {int} models.Merchants
// @Failure 403 body is empty
// @router / [post]
func (c *MerchantsController) Post() {
	var v requests.MerchantRequest
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)
	observability.Logger(c.Ctx.Request.Context()).Info("Request received", "request", v)

	statusCode := 400
	statusMessage := "Internal Server Error"
	result := &responses.Merchants{}

	if v.MerchantName == "" || v.MerchantCode == "" || v.OperatorCode == "" {
		observability.Logger(c.Ctx.Request.Context()).Info("Missing required fields in merchant request", "request", v)
		c.Data["json"] = errors.New("Error: missing required fields")
		statusCode = 400
		statusMessage = "Missing required fields"

		resp := responses.MerchantResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
		c.Data["json"] = resp
		c.ServeJSON()
		return
	}

	// Create a reference number using MerchantCode and current timestamp
	merchRef := v.MerchantCode + "-" + time.Now().Format("20060102150405")

	// Create merchant ID using current date (YYYYMMDD format), a dot and current timestamp
	merchantId := time.Now().Format("20060102") + "." + time.Now().Format("150405")

	merchant := models.Merchants{
		MerchantId:              merchantId,
		MerchantName:            v.MerchantName,
		MerchantCode:            v.MerchantCode,
		MerchantReferenceNumber: merchRef,
		Description:             v.Description,
		Operator:                v.OperatorCode,
	}

	if _, err := models.AddMerchants(&merchant); err == nil {
		observability.Logger(c.Ctx.Request.Context()).Info("Merchant created successfully", "merchant", merchant)
		c.Ctx.Output.SetStatus(200)
		statusCode = 200
		statusMessage = "Created"
		c.Data["json"] = responses.MerchantResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result: &responses.Merchants{
				MerchantId:              merchant.MerchantId,
				MerchantName:            merchant.MerchantName,
				MerchantCode:            merchant.MerchantCode,
				MerchantReferenceNumber: merchant.MerchantReferenceNumber,
				Description:             merchant.Description,
				Operator:                merchant.Operator,
				DateCreated:             merchant.DateCreated,
				Active:                  merchant.Active,
			},
		}
	} else {
		observability.Logger(c.Ctx.Request.Context()).Error("Failed to create merchant", "error", err)
		statusCode = 501
		statusMessage = err.Error()
		c.Data["json"] = responses.MerchantResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
	}
	c.ServeJSON()
}

// GetOne ...
// @Title Get One
// @Description get Merchants by id
// @Param	id		path 	string	true		"The key for staticblock"
// @Success 200 {object} models.Merchants
// @Failure 403 :id is empty
// @router /:id [get]
func (c *MerchantsController) GetOne() {
	idStr := c.Ctx.Input.Param(":id")
	v, err := models.GetMerchantsById(idStr)
	statusCode := 404
	statusMessage := "Not Found"
	result := &responses.Merchants{}
	if err != nil {
		observability.Logger(c.Ctx.Request.Context()).Error("Failed to get merchant by ID", "error", err)
		statusMessage = "Not Found: " + err.Error()
		c.Data["json"] = responses.MerchantResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
	} else {
		statusCode = 200
		statusMessage = "OK"
		result = &responses.Merchants{
			MerchantId:              v.MerchantId,
			MerchantName:            v.MerchantName,
			MerchantCode:            v.MerchantCode,
			MerchantReferenceNumber: v.MerchantReferenceNumber,
			Description:             v.Description,
			Operator:                v.Operator,
			DateCreated:             v.DateCreated,
			Active:                  v.Active,
		}
		c.Data["json"] = responses.MerchantResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
	}
	c.ServeJSON()
}

// GetAll ...
// @Title Get All
// @Description get Merchants
// @Param	query	query	string	false	"Filter. e.g. col1:v1,col2:v2 ..."
// @Param	fields	query	string	false	"Fields returned. e.g. col1,col2 ..."
// @Param	sortby	query	string	false	"Sorted-by fields. e.g. col1,col2 ..."
// @Param	order	query	string	false	"Order corresponding to each sortby field, if single value, apply to all sortby fields. e.g. desc,asc ..."
// @Param	limit	query	string	false	"Limit the size of result set. Must be an integer"
// @Param	offset	query	string	false	"Start position of result set. Must be an integer"
// @Success 200 {object} models.Merchants
// @Failure 403
// @router / [get]
func (c *MerchantsController) GetAll() {
	var fields []string
	var sortby []string
	var order []string
	var query = make(map[string]string)
	var limit int64 = 10
	var offset int64
	observability.Logger(c.Ctx.Request.Context()).Info("Fetching all merchants with query", "query", query, "fields", fields, "sortby", sortby, "order", order, "offset", offset, "limit", limit)

	statusCode := 400
	statusMessage := "Bad Request"
	result := []*responses.Merchants{}

	// fields: col1,col2,entity.col3
	if v := c.GetString("fields"); v != "" {
		fields = strings.Split(v, ",")
	}
	// limit: 10 (default is 10)
	if v, err := c.GetInt64("limit"); err == nil {
		limit = v
	}
	// offset: 0 (default is 0)
	if v, err := c.GetInt64("offset"); err == nil {
		offset = v
	}
	// sortby: col1,col2
	if v := c.GetString("sortby"); v != "" {
		sortby = strings.Split(v, ",")
	}
	// order: desc,asc
	if v := c.GetString("order"); v != "" {
		order = strings.Split(v, ",")
	}
	// query: k:v,k:v
	if v := c.GetString("query"); v != "" {
		for _, cond := range strings.Split(v, ",") {
			kv := strings.SplitN(cond, ":", 2)
			if len(kv) != 2 {
				c.Data["json"] = errors.New("Error: invalid query key/value pair")
				c.ServeJSON()
				return
			}
			k, v := kv[0], kv[1]
			query[k] = v
		}
	}

	l, err := models.GetAllMerchants(query, fields, sortby, order, offset, limit)
	if err != nil {
		observability.Logger(c.Ctx.Request.Context()).Error("Failed to get all merchants", "error", err)
		c.Data["json"] = responses.MerchantsResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
	} else {
		observability.Logger(c.Ctx.Request.Context()).Info("Successfully fetched all merchants", "result", l)
		for _, merchant := range l {
			// observability.Logger(c.Ctx.Request.Context()).Info("Fetched merchant", "merchant", merchant)
			m := merchant.(models.Merchants)

			respData := responses.Merchants{
				MerchantId:              m.MerchantId,
				MerchantName:            m.MerchantName,
				MerchantCode:            m.MerchantCode,
				MerchantReferenceNumber: m.MerchantReferenceNumber,
				Description:             m.Description,
				Operator:                m.Operator,
				DateCreated:             m.DateCreated,
				Active:                  m.Active,
			}
			result = append(result, &respData)
		}
		statusCode = 200
		statusMessage = "OK"
		c.Data["json"] = responses.MerchantsResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
	}
	c.ServeJSON()
}

// Put ...
// @Title Put
// @Description update the Merchants
// @Param	id		path 	string	true		"The id you want to update"
// @Param	body		body 	requests.UpdateMerchantRequest	true		"body for Merchants content"
// @Success 200 {object} models.Merchants
// @Failure 403 :id is not int
// @router /:id [put]
func (c *MerchantsController) Put() {
	idStr := c.Ctx.Input.Param(":id")
	v := requests.UpdateMerchantRequest{}
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)

	statusCode := 400
	statusMessage := "Bad Request"
	result := &responses.Merchants{}

	if merchant, err := models.GetMerchantsById(idStr); err != nil {
		observability.Logger(c.Ctx.Request.Context()).Error("Failed to get merchant by ID", "error", err)
		c.Data["json"] = responses.MerchantResponseDTO{
			StatusCode:    statusCode,
			StatusMessage: statusMessage,
			Result:        result,
		}
		c.ServeJSON()
		return
	} else {
		merchantReq := models.Merchants{
			MerchantId:              idStr,
			MerchantName:            v.MerchantName,
			Description:             v.Description,
			Operator:                merchant.Operator,
			MerchantCode:            merchant.MerchantCode,
			MerchantReferenceNumber: merchant.MerchantReferenceNumber,
			Active:                  merchant.Active,
			DateCreated:             merchant.DateCreated,
			DateModified:            time.Now(),
			CreatedBy:               merchant.CreatedBy,
			ModifiedBy:              merchant.ModifiedBy,
		}
		if err := models.UpdateMerchantsById(&merchantReq); err == nil {
			c.Data["json"] = "OK"
			statusCode = 200
			statusMessage = "OK"
			result = &responses.Merchants{
				MerchantId:              merchantReq.MerchantId,
				MerchantName:            merchantReq.MerchantName,
				Description:             merchantReq.Description,
				Operator:                merchantReq.Operator,
				MerchantCode:            merchantReq.MerchantCode,
				MerchantReferenceNumber: merchantReq.MerchantReferenceNumber,
				Active:                  merchantReq.Active,
				DateCreated:             merchantReq.DateCreated,
			}
			c.Data["json"] = responses.MerchantResponseDTO{
				StatusCode:    statusCode,
				StatusMessage: statusMessage,
				Result:        result,
			}
		} else {
			statusCode = 500
			statusMessage = "Internal Server Error"
			c.Data["json"] = responses.MerchantResponseDTO{
				StatusCode:    statusCode,
				StatusMessage: statusMessage,
				Result:        result,
			}
		}
	}
	c.ServeJSON()
}

// Delete ...
// @Title Delete
// @Description delete the Merchants
// @Param	id		path 	string	true		"The id you want to delete"
// @Success 200 {string} delete success!
// @Failure 403 id is empty
// @router /:id [delete]
func (c *MerchantsController) Delete() {
	idStr := c.Ctx.Input.Param(":id")
	if err := models.DeleteMerchants(idStr); err == nil {
		c.Data["json"] = "OK"
	} else {
		c.Data["json"] = err.Error()
	}
	c.ServeJSON()
}
