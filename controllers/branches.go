package controllers

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"system_service/controllers/functions"
	"system_service/internal/observability"
	"system_service/models"
	"system_service/structs/requests"
	"system_service/structs/responses"

	beego "github.com/beego/beego/v2/server/web"
)

// BranchesController operations for Branches
type BranchesController struct {
	beego.Controller
}

// URLMapping ...
func (c *BranchesController) URLMapping() {
	c.Mapping("Post", c.Post)
	c.Mapping("GetOne", c.GetOne)
	c.Mapping("GetAll", c.GetAll)
	c.Mapping("Put", c.Put)
	c.Mapping("Delete", c.Delete)
}

// Post ...
// @Title Post
// @Description create Branches
// @Param	body		body 	requests.BranchRequestDTO	true		"body for Branches content"
// @Success 201 {int} models.Branches
// @Failure 403 body is empty
// @router / [post]
func (c *BranchesController) Post() {
	var v requests.BranchRequestDTO
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)

	observability.Logger(c.Ctx.Request.Context()).Debug("verifying branch users")

	branchManagerID, _ := strconv.ParseInt(v.BranchManager, 10, 64)
	branchUserCheck := functions.GetUserDetails(&c.Controller, branchManagerID)
	branchManager := models.Users{}

	if branchUserCheck.StatusCode == 200 {
		branchManager = *branchUserCheck.User
	} else {
		observability.Logger(c.Ctx.Request.Context()).Error("Branch manager ID not found")
	}
	userid, _ := strconv.ParseInt(v.AddedBy, 10, 64)

	userCheck := functions.GetUserDetails(&c.Controller, userid)
	errorCode := 302
	message := "Error adding branch. User not found"

	if userCheck.StatusCode == 200 {
		if country, err := models.GetCountriesByCode(c.Ctx.Request.Context(), v.CountryCode); err == nil {
			var branch models.Branches = models.Branches{Branch: v.Branch, Country: country, Location: v.Location, PhoneNumber: v.PhoneNumber, Active: 1, DateCreated: time.Now(), DateModified: time.Now(), CreatedBy: int(userid), ModifiedBy: int(userid), BranchManager: &branchManager}
			if _, err := models.AddBranches(c.Ctx.Request.Context(), &branch); err == nil {
				errorCode = 200
				message = "Branch added successfully"
				resp := responses.BranchResponseDTO{StatusCode: errorCode, Branch: &branch, StatusDesc: message}
				c.Ctx.Output.SetStatus(200)
				c.Data["json"] = resp
			} else {
				observability.Logger(c.Ctx.Request.Context()).Info("Error adding branch ")
				if strings.Contains(strings.ToUpper(err.Error()), "DUPLICATE") || strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
					errorCode = 301
					message = "Branch already exists with the same name in the specified country"
				} else {
					errorCode = 608
					message = "Error adding branch. Please try again later"
				}
				resp := responses.BranchResponseDTO{StatusCode: errorCode, Branch: nil, StatusDesc: message}
				c.Data["json"] = resp
			}
		} else {
			observability.Logger(c.Ctx.Request.Context()).Info("Error adding branch ")
			errorCode = 608
			message = "Error getting specified country. Please try again later"
			resp := responses.BranchResponseDTO{StatusCode: errorCode, Branch: nil, StatusDesc: message}
			c.Data["json"] = resp
		}
	} else {
		observability.Logger(c.Ctx.Request.Context()).Info("Error::: User not found ")
		errorCode = 608
		message = "Error adding branch. User not found"
		resp := responses.BranchResponseDTO{StatusCode: errorCode, Branch: nil, StatusDesc: message}
		c.Data["json"] = resp
	}

	c.ServeJSON()
}

// GetOne ...
// @Title Get One
// @Description get Branches by id
// @Param	id		path 	string	true		"The key for staticblock"
// @Success 200 {object} models.Branches
// @Failure 403 :id is empty
// @router /:id [get]
func (c *BranchesController) GetOne() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Info("Getting branch details:: ")
	v, err := models.GetBranchesById(c.Ctx.Request.Context(), id)
	if err != nil {
		observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("Error getting branch ")
		resp := responses.BranchResponseDTO{StatusCode: 402, Branch: nil, StatusDesc: "Error getting branch"}
		c.Data["json"] = resp
	} else {
		resp := responses.BranchResponseDTO{StatusCode: 200, Branch: v, StatusDesc: "Branch details fetched successfully"}
		c.Data["json"] = resp
	}
	c.ServeJSON()
}

// GetAll ...
// @Title Get All
// @Description get Branches
// @Param	query	query	string	false	"Filter. e.g. col1:v1,col2:v2 ..."
// @Param	fields	query	string	false	"Fields returned. e.g. col1,col2 ..."
// @Param	sortby	query	string	false	"Sorted-by fields. e.g. col1,col2 ..."
// @Param	order	query	string	false	"Order corresponding to each sortby field, if single value, apply to all sortby fields. e.g. desc,asc ..."
// @Param	limit	query	string	false	"Limit the size of result set. Must be an integer"
// @Param	offset	query	string	false	"Start position of result set. Must be an integer"
// @Success 200 {object} models.Branches
// @Failure 403
// @router / [get]
func (c *BranchesController) GetAll() {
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
				c.Data["json"] = errors.New("Error: invalid query key/value pair")
				c.ServeJSON()
				return
			}
			k, v := kv[0], kv[1]
			query[k] = v
		}
	}

	l, err := models.GetAllBranches(c.Ctx.Request.Context(), query, fields, sortby, order, offset, limit)
	if err != nil {
		observability.Logger(c.Ctx.Request.Context()).Info("Error fetching branches ")
		resp := responses.BranchesResponseDTO{StatusCode: 608, Branches: nil, StatusDesc: "Error fetching branches"}
		c.Data["json"] = resp
	} else {
		resp := responses.BranchesResponseDTO{StatusCode: 200, Branches: &l, StatusDesc: "Branches fetched successfully"}
		c.Data["json"] = resp
	}
	c.ServeJSON()
}

// Put ...
// @Title Put
// @Description update the Branches
// @Param	id		path 	string	true		"The id you want to update"
// @Param	body		body 	requests.BranchRequestDTO	true		"body for Branches content"
// @Success 200 {object} responses.BranchResponseDTO
// @Failure 403 :id is not int
// @router /:id [put]
func (c *BranchesController) Put() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	v := models.Branches{BranchId: id}
	var r requests.BranchRequestDTO
	json.Unmarshal(c.Ctx.Input.RequestBody, &r)

	if branch, err := models.GetBranchesById(c.Ctx.Request.Context(), id); err == nil {
		if country, err := models.GetCountriesByCode(c.Ctx.Request.Context(), r.CountryCode); err == nil {
			userid, _ := strconv.ParseInt(r.AddedBy, 10, 64)

			userCheck := functions.GetUserDetails(&c.Controller, userid)
			if userCheck.StatusCode == 200 {
				v.Branch = r.Branch
				v.Country = country
				v.ModifiedBy = int(userid)
				v.PhoneNumber = r.PhoneNumber
				v.DateCreated = branch.DateCreated
				v.DateModified = time.Now()
				v.Active = branch.Active
				v.CreatedBy = branch.CreatedBy
				v.Location = r.Location
				if err := models.UpdateBranchesById(c.Ctx.Request.Context(), &v); err == nil {
					resp := responses.BranchResponseDTO{StatusCode: 200, Branch: &v, StatusDesc: "Branch updated successfully"}
					c.Ctx.Output.SetStatus(200)
					c.Data["json"] = resp
				} else {
					observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("Branch update failed")
					resp := responses.BranchResponseDTO{StatusCode: 608, Branch: nil, StatusDesc: "Branch update failed"}
					c.Data["json"] = resp
				}
			} else {
				observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("User not found")
				resp := responses.BranchResponseDTO{StatusCode: 608, Branch: nil, StatusDesc: "Branch update failed. User not found"}
				c.Data["json"] = resp
			}
		} else {
			observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Info("Error adding branch ")
			resp := responses.BranchResponseDTO{StatusCode: 608, Branch: nil, StatusDesc: "Error getting specified country"}
			c.Data["json"] = resp
		}
	} else {
		resp := responses.BranchResponseDTO{StatusCode: 301, Branch: nil, StatusDesc: "Branch update failed. Branch not found"}
		c.Ctx.Output.SetStatus(301)
		c.Data["json"] = resp
	}

	c.ServeJSON()
}

// UpdateBranchManager ...
// @Title Put Branch Manager
// @Description update the Branches manager
// @Param	id		path 	string	true		"The id you want to update"
// @Param	body		body 	models.Branches	true		"body for Branches content"
// @Success 200 {object} responses.BranchResponseDTO
// @Failure 403 :id is not int
// @router /branch-manager/:id [put]
func (c *BranchesController) UpdateBranchManager() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)

	var v requests.BranchManagerRequestDTO
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)
	userId, _ := strconv.ParseInt(v.BranchManager, 0, 64)

	if user, err := models.GetUsersById(c.Ctx.Request.Context(), userId); err == nil {

		if branch, err := models.GetBranchesById(c.Ctx.Request.Context(), id); err == nil {
			branch.BranchManager = user
			if err := models.UpdateBranchesById(c.Ctx.Request.Context(), branch); err == nil {
				resp := responses.BranchResponseDTO{StatusCode: 200, Branch: branch, StatusDesc: "Branch updated successfully"}
				c.Ctx.Output.SetStatus(200)
				c.Data["json"] = resp
			} else {
				observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("Branch update failed")
				resp := responses.BranchResponseDTO{StatusCode: 608, Branch: nil, StatusDesc: "Branch update failed"}
				c.Data["json"] = resp
			}
		} else {
			observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("Branch update failed")
			resp := responses.BranchResponseDTO{StatusCode: 608, Branch: nil, StatusDesc: "Branch update failed. Branch not found"}
			c.Data["json"] = resp
		}

	} else {
		observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("Branch update failed")
		resp := responses.BranchResponseDTO{StatusCode: 608, Branch: nil, StatusDesc: "Branch update failed. User not found"}
		c.Data["json"] = resp
	}

	c.ServeJSON()
}

// Delete ...
// @Title Delete
// @Description delete the Branches
// @Param	id		path 	string	true		"The id you want to delete"
// @Success 200 {string} delete success!
// @Failure 403 id is empty
// @router /:id [delete]
func (c *BranchesController) Delete() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	message := "Deleted"
	if branch, err := models.GetBranchesById(c.Ctx.Request.Context(), id); err == nil {
		if branch.BranchManager != nil {
			branch.BranchManager = nil
			err := models.UpdateBranchesById(c.Ctx.Request.Context(), branch)
			if err != nil {
				observability.Logger(c.Ctx.Request.Context()).With("branch_id", id).Error("Failed to update branch manager ")
			}
		}
		if err := models.DeleteBranches(c.Ctx.Request.Context(), id); err == nil {
			resp := responses.StringResponseDTO{StatusCode: 200, Value: &message, StatusDesc: "Branch deleted successfully"}
			c.Ctx.Output.SetStatus(200)
			c.Data["json"] = resp
		} else {
			message = "Deletion Failed:: " + err.Error()
			resp := responses.StringResponseDTO{StatusCode: 301, Value: &message, StatusDesc: "Branch deletion failed"}
			c.Ctx.Output.SetStatus(301)
			c.Data["json"] = resp
		}
	} else {
		message = "Deletion Failed:: " + err.Error()
		resp := responses.StringResponseDTO{StatusCode: 301, Value: &message, StatusDesc: "Branch deletion failed. Branch not found"}
		c.Ctx.Output.SetStatus(301)
		c.Data["json"] = resp
	}

	c.ServeJSON()
}
