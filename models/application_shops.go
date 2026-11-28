package models

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/beego/beego/v2/client/orm"
)

type ApplicationShops struct {
	Id           int64        `orm:"auto;column(application_shop_id)"`
	Application  *Application `orm:"rel(fk)"`
	Shop         string       `orm:"column(shop_id);size(255)"`
	ShowBanner   bool         `orm:"type(boolean)"`
	BannerImages string       `orm:"type(text)"`
	BorderRadius float64      `orm:"type(double)"`
	BaseUrl      string       `orm:"type(text)"`
	DateCreated  time.Time    `orm:"type(datetime);auto_now_add"`
	DateModified time.Time    `orm:"type(datetime);auto_now"`
	CreatedBy    string
	ModifiedBy   string
	Active       int
}

func init() {
	orm.RegisterModel(new(ApplicationShops))
}

// AddApplicationShops insert a new ApplicationShops into database and returns
// last inserted Id on success.
func AddApplicationShops(m *ApplicationShops, contexts ...context.Context) (id int64, err error) {
	ctx := context.WithoutCancel(modelContext(contexts))
	o := orm.NewOrm()
	id, err = o.InsertWithCtx(ctx, m)
	return
}

// GetApplicationShopsById retrieves ApplicationShops by Id. Returns error if
// Id doesn't exist
func GetApplicationShopsById(id int64, contexts ...context.Context) (v *ApplicationShops, err error) {
	ctx := modelContext(contexts)
	o := orm.NewOrm()
	v = &ApplicationShops{Id: id}
	if err = o.QueryTable(new(ApplicationShops)).Filter("Id", id).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

func GetApplicationShopsByAppAndShop(appcode string, shopid string, contexts ...context.Context) (v *ApplicationShops, err error) {
	ctx := modelContext(contexts)
	o := orm.NewOrm()
	v = &ApplicationShops{}
	if err = o.QueryTable(new(ApplicationShops)).Filter("Application__ApplicationCode", appcode).Filter("Shop", shopid).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetAllApplicationShops retrieves all ApplicationShops matches certain condition. Returns empty list if
// no records exist
func GetAllApplicationShops(query map[string]string, fields []string, sortby []string, order []string,
	offset int64, limit int64, contexts ...context.Context) (ml []interface{}, err error) {
	ctx := modelContext(contexts)
	o := orm.NewOrm()
	qs := o.QueryTable(new(ApplicationShops))
	// query k=v
	for k, v := range query {
		// rewrite dot-notation to Object__Attribute
		k = strings.Replace(k, ".", "__", -1)
		qs = qs.Filter(k, v)
	}
	// order by:
	var sortFields []string
	if len(sortby) != 0 {
		if len(sortby) == len(order) {
			// 1) for each sort field, there is an associated order
			for i, v := range sortby {
				orderby := ""
				if order[i] == "desc" {
					orderby = "-" + v
				} else if order[i] == "asc" {
					orderby = v
				} else {
					return nil, errors.New("Error: Invalid order. Must be either [asc|desc]")
				}
				sortFields = append(sortFields, orderby)
			}
			qs = qs.OrderBy(sortFields...)
		} else if len(sortby) != len(order) && len(order) == 1 {
			// 2) there is exactly one order, all the sorted fields will be sorted by this order
			for _, v := range sortby {
				orderby := ""
				if order[0] == "desc" {
					orderby = "-" + v
				} else if order[0] == "asc" {
					orderby = v
				} else {
					return nil, errors.New("Error: Invalid order. Must be either [asc|desc]")
				}
				sortFields = append(sortFields, orderby)
			}
		} else if len(sortby) != len(order) && len(order) != 1 {
			return nil, errors.New("Error: 'sortby', 'order' sizes mismatch or 'order' size is not 1")
		}
	} else {
		if len(order) != 0 {
			return nil, errors.New("Error: unused 'order' fields")
		}
	}

	var l []ApplicationShops
	qs = qs.OrderBy(sortFields...).RelatedSel()
	if _, err = qs.Limit(limit, offset).AllWithCtx(ctx, &l, fields...); err == nil {
		if len(fields) == 0 {
			for _, v := range l {
				ml = append(ml, v)
			}
		} else {
			// trim unused fields
			for _, v := range l {
				m := make(map[string]interface{})
				val := reflect.ValueOf(v)
				for _, fname := range fields {
					m[fname] = val.FieldByName(fname).Interface()
				}
				ml = append(ml, m)
			}
		}
		return ml, nil
	}
	return nil, err
}

// UpdateApplicationShops updates ApplicationShops by Id and returns error if
// the record to be updated doesn't exist
func UpdateApplicationShopsById(m *ApplicationShops, contexts ...context.Context) (err error) {
	ctx := context.WithoutCancel(modelContext(contexts))
	o := orm.NewOrm()
	v := ApplicationShops{Id: m.Id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(ctx, &v); err == nil {
		_, err = o.UpdateWithCtx(ctx, m)
	}
	return
}

// DeleteApplicationShops deletes ApplicationShops by Id and returns error if
// the record to be deleted doesn't exist
func DeleteApplicationShops(id int64, contexts ...context.Context) (err error) {
	ctx := context.WithoutCancel(modelContext(contexts))
	o := orm.NewOrm()
	v := ApplicationShops{Id: id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(ctx, &v); err == nil {
		_, err = o.DeleteWithCtx(ctx, &ApplicationShops{Id: id})
	}
	return
}
