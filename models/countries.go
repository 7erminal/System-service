package models

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"system_service/internal/observability"

	"github.com/beego/beego/v2/client/orm"
)

type Countries struct {
	CountryId       int64       `orm:"auto"`
	Country         string      `orm:"size(255)"`
	Description     string      `orm:"size(500)"`
	CountryCode     string      `orm:"size(20)"`
	DefaultCurrency *Currencies `orm:"rel(fk);column(default_currency)"`
	DateCreated     time.Time   `orm:"type(datetime)"`
	DateModified    time.Time   `orm:"type(datetime)"`
	CreatedBy       int
	ModifiedBy      int
}

func init() {
	orm.RegisterModel(new(Countries))
}

func (u *Countries) TableName() string {
	return "countries"
}

// AddCountries insert a new Countries into database and returns
// last inserted Id on success.
func AddCountries(ctx context.Context, m *Countries) (id int64, err error) {
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	id, err = o.InsertWithCtx(ctx, m)
	if err == nil {
		observability.Logger(ctx).Info("database row created", "entity", "countries", "country_id", id)
	}
	return
}

// GetCountriesById retrieves Countries by Id. Returns error if
// Id doesn't exist
func GetCountriesById(ctx context.Context, id int64) (v *Countries, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Countries{CountryId: id}
	if err = o.QueryTable(new(Countries)).Filter("CountryId", id).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetCountriesByCode retrieves Countries by Code. Returns error if
// Code doesn't exist
func GetCountriesByCode(ctx context.Context, countryCode string) (v *Countries, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Countries{CountryCode: countryCode}
	if err = o.QueryTable(new(Countries)).Filter("CountryCode", countryCode).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetAllCountries retrieves all Countries matches certain condition. Returns empty list if
// no records exist
func GetAllCountries(ctx context.Context, query map[string]string, fields []string, sortby []string, order []string,
	offset int64, limit int64) (ml []interface{}, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	qs := o.QueryTable(new(Countries))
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

	var l []Countries
	qs = qs.OrderBy(sortFields...).RelatedSel()
	if _, err = qs.AllWithCtx(ctx, &l, fields...); err == nil {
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

// UpdateCountries updates Countries by Id and returns error if
// the record to be updated doesn't exist
func UpdateCountriesById(ctx context.Context, m *Countries) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Countries{CountryId: m.CountryId}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.UpdateWithCtx(ctx, m); err == nil {
			observability.Logger(ctx).Info("database row updated", "entity", "countries", "country_id", v.CountryId, "rows", num)
		}
	}
	return
}

// DeleteCountries deletes Countries by Id and returns error if
// the record to be deleted doesn't exist
func DeleteCountries(ctx context.Context, id int64) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Countries{CountryId: id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.DeleteWithCtx(ctx, &Countries{CountryId: id}); err == nil {
			observability.Logger(ctx).Info("database row deleted", "entity", "countries", "country_id", v.CountryId, "rows", num)
		}
	}
	return
}
