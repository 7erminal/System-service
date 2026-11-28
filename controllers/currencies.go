package controllers

import (
	"system_service/observability"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"system_service/controllers/functions"
	"system_service/models"
	"system_service/structs/requests"
	"system_service/structs/responses"
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

// CurrenciesController operations for Currencies
type CurrenciesController struct {
	beego.Controller
}

// URLMapping ...
func (c *CurrenciesController) URLMapping() {
	c.Mapping("Post", c.Post)
	c.Mapping("GetOne", c.GetOne)
	c.Mapping("GetAll", c.GetAll)
	c.Mapping("Put", c.Put)
	c.Mapping("Delete", c.Delete)
	c.Mapping("GetOneByName", c.GetOneByName)
	c.Mapping("GetOneBySymbol", c.GetOneBySymbol)
}

// Post ...
// @Title Post
// @Description create Currencies
// @Param	body		body 	requests.CurrenciesRequestDTO	true		"body for Currencies content"
// @Success 201 {int} models.Currencies
// @Failure 403 body is empty
// @router / [post]
func (c *CurrenciesController) Post() {
	var v requests.CurrenciesRequestDTO
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)

	userid := v.AddedBy
	userCheck := functions.GetUserDetails(&c.Controller, userid)

	if userCheck.StatusCode == 200 {
		var currency models.Currencies = models.Currencies{
			Symbol:       v.Symbol,
			Currency:     v.Currency,
			DateCreated:  time.Now(),
			DateModified: time.Now(),
			CreatedBy:    userid,
			ModifiedBy:   userid,
			Active:       1,
		}
		if _, err := models.AddCurrencies(&currency, c.Ctx.Request.Context()); err == nil {
			currencyIdStr := strconv.FormatInt(currency.CurrencyId, 10)
			currencyResp := responses.Currencies{
				CurrencyId: currencyIdStr,
				Symbol:     currency.Symbol,
				Currency:   currency.Currency,
			}
			resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 200), Result: &currencyResp, StatusDesc: "Currency added successfully"}
			c.Ctx.Output.SetStatus(200)
			c.Data["json"] = resp
		} else {

			resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 608), Result: nil, StatusDesc: "Error adding currency"}
			c.Data["json"] = resp
		}
	} else {

		resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 500), Result: nil, StatusDesc: "Error adding currency"}
		c.Data["json"] = resp
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}

// GetOne ...
// @Title Get One
// @Description get Currencies by id
// @Param	id		path 	string	true		"The key for staticblock"
// @Success 200 {object} models.Currencies
// @Failure 403 :id is empty
// @router /:id [get]
func (c *CurrenciesController) GetOne() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	v, err := models.GetCurrenciesById(id, c.Ctx.Request.Context())
	if err != nil {
		observability.BusinessError(c.Ctx.Request.Context(), "legacy_error")
		c.Data["json"] = "Internal server error"

		resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 608), Result: nil, StatusDesc: "Error fetching currency by id"}
		c.Ctx.Output.SetStatus(200)
		c.Data["json"] = resp
		// c.Ctx.Output.SetStatus(403)
	} else {
		currencyIdStr := strconv.FormatInt(v.CurrencyId, 10)
		currencyResp := responses.Currencies{
			CurrencyId: currencyIdStr,
			Symbol:     v.Symbol,
			Currency:   v.Currency,
		}
		resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 200), Result: &currencyResp, StatusDesc: "Currency fetched successfully"}
		c.Data["json"] = resp
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}

// GetOneByName ...
// @Title Get One By Name
// @Description get Currencies by name
// @Param	name		path 	string	true		"The key for staticblock"
// @Success 200 {object} models.Currencies
// @Failure 403 :name is empty
// @router /name/:name [get]
func (c *CurrenciesController) GetOneByName() {
	name := c.Ctx.Input.Param(":name")
	v, err := models.GetCurrenciesByName(name, c.Ctx.Request.Context())
	if err != nil {
		observability.BusinessError(c.Ctx.Request.Context(), "legacy_error")
		c.Data["json"] = "Internal server error"
	} else {
		currencyIdStr := strconv.FormatInt(v.CurrencyId, 10)
		currencyResp := responses.Currencies{
			CurrencyId: currencyIdStr,
			Symbol:     v.Symbol,
			Currency:   v.Currency,
		}
		resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 200), Result: &currencyResp, StatusDesc: "Currency fetched successfully"}
		c.Data["json"] = resp
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}

// GetOneBySymbol ...
// @Title Get One By Symbol
// @Description get Currencies by symbol
// @Param	symbol		path 	string	true		"The key for staticblock"
// @Success 200 {object} models.Currencies
// @Failure 403 :symbol is empty
// @router /symbol/:symbol [get]
func (c *CurrenciesController) GetOneBySymbol() {
	symbol := c.Ctx.Input.Param(":symbol")
	v, err := models.GetCurrenciesBySymbol(symbol, c.Ctx.Request.Context())
	if err != nil {
		observability.BusinessError(c.Ctx.Request.Context(), "legacy_error")
		c.Data["json"] = "Internal server error"
	} else {
		currencyIdStr := strconv.FormatInt(v.CurrencyId, 10)
		currencyResp := responses.Currencies{
			CurrencyId: currencyIdStr,
			Symbol:     v.Symbol,
			Currency:   v.Currency,
		}
		resp := responses.CurrencyResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 200), Result: &currencyResp, StatusDesc: "Currency fetched successfully"}
		c.Data["json"] = resp
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}

// GetAll ...
// @Title Get All
// @Description get Currencies
// @Param	query	query	string	false	"Filter. e.g. col1:v1,col2:v2 ..."
// @Param	fields	query	string	false	"Fields returned. e.g. col1,col2 ..."
// @Param	sortby	query	string	false	"Sorted-by fields. e.g. col1,col2 ..."
// @Param	order	query	string	false	"Order corresponding to each sortby field, if single value, apply to all sortby fields. e.g. desc,asc ..."
// @Param	limit	query	string	false	"Limit the size of result set. Must be an integer"
// @Param	offset	query	string	false	"Start position of result set. Must be an integer"
// @Success 200 {object} models.Currencies
// @Failure 403
// @router / [get]
func (c *CurrenciesController) GetAll() {
	var fields []string
	var sortby []string
	var order []string
	var query = make(map[string]string)
	var limit int64 = 10
	var offset int64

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
				observability.BusinessError(c.Ctx.Request.Context(), "invalid_query")
				c.Data["json"] = errors.New("Error: invalid query key/value pair")
				observability.PrepareLegacy(&c.Controller)
				c.ServeJSON()
				return
			}
			k, v := kv[0], kv[1]
			query[k] = v
		}
	}

	l, err := models.GetAllCurrencies(query, fields, sortby, order, offset, limit, c.Ctx.Request.Context())
	if err != nil {

		resp := responses.CurrenciesResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 605), Result: nil, StatusDesc: "Error fetching currencies"}
		c.Data["json"] = resp
	} else {
		currenciesResp := []responses.Currencies{}
		for _, urs := range l {
			v := urs.(models.Currencies)
			currencyIdStr := strconv.FormatInt(v.CurrencyId, 10)
			m := responses.Currencies{
				CurrencyId: currencyIdStr,
				Symbol:     v.Symbol,
				Currency:   v.Currency,
			}
			currenciesResp = append(currenciesResp, m)
		}
		resp := responses.CurrenciesResponseDTO{StatusCode: observability.LegacyCode(c.Ctx.Request.Context(), 200), Result: &currenciesResp, StatusDesc: "Currencies fetched successfully"}
		c.Data["json"] = resp
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}

// Put ...
// @Title Put
// @Description update the Currencies
// @Param	id		path 	string	true		"The id you want to update"
// @Param	body		body 	models.Currencies	true		"body for Currencies content"
// @Success 200 {object} models.Currencies
// @Failure 403 :id is not int
// @router /:id [put]
func (c *CurrenciesController) Put() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	v := models.Currencies{CurrencyId: id}
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)
	if err := models.UpdateCurrenciesById(&v, c.Ctx.Request.Context()); err == nil {
		c.Data["json"] = "OK"
	} else {
		observability.BusinessError(c.Ctx.Request.Context(), "legacy_error")
		c.Data["json"] = "Internal server error"
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}

// Delete ...
// @Title Delete
// @Description delete the Currencies
// @Param	id		path 	string	true		"The id you want to delete"
// @Success 200 {string} delete success!
// @Failure 403 id is empty
// @router /:id [delete]
func (c *CurrenciesController) Delete() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	if err := models.DeleteCurrencies(id, c.Ctx.Request.Context()); err == nil {
		c.Data["json"] = "OK"
	} else {
		observability.BusinessError(c.Ctx.Request.Context(), "legacy_error")
		c.Data["json"] = "Internal server error"
	}
	observability.PrepareLegacy(&c.Controller)
	c.ServeJSON()
}
