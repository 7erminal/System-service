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

type Currencies struct {
	CurrencyId   int64     `orm:"auto;omitempty"`
	Symbol       string    `orm:"size(20)"`
	Currency     string    `orm:"size(50)"`
	Active       int       `orm:"omitempty"`
	DateCreated  time.Time `orm:"type(datetime);omitempty"`
	DateModified time.Time `orm:"type(datetime);omitempty"`
	CreatedBy    int       `orm:"omitempty"`
	ModifiedBy   int       `orm:"omitempty"`
}

func init() {
	orm.RegisterModel(new(Currencies))
}

// AddCurrencies insert a new Currencies into database and returns
// last inserted Id on success.
func AddCurrencies(ctx context.Context, m *Currencies) (id int64, err error) {
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	id, err = o.InsertWithCtx(ctx, m)
	if err == nil {
		observability.Logger(ctx).Info("database row created", "entity", "currencies", "currency_id", id)
	}
	return
}

// GetCurrenciesById retrieves Currencies by Id. Returns error if
// Id doesn't exist
func GetCurrenciesById(ctx context.Context, id int64) (v *Currencies, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Currencies{CurrencyId: id}
	if err = o.QueryTable(new(Currencies)).Filter("CurrencyId", id).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetCurrenciesById retrieves Currencies by Id. Returns error if
// Id doesn't exist
func GetCurrenciesByName(ctx context.Context, currency string) (v *Currencies, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Currencies{Currency: currency}
	if err = o.QueryTable(new(Currencies)).Filter("Currency", currency).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetAllCurrencies retrieves all Currencies matches certain condition. Returns empty list if
// no records exist
func GetAllCurrencies(ctx context.Context, query map[string]string, fields []string, sortby []string, order []string,
	offset int64, limit int64) (ml []interface{}, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	qs := o.QueryTable(new(Currencies))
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

	var l []Currencies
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

// UpdateCurrencies updates Currencies by Id and returns error if
// the record to be updated doesn't exist
func UpdateCurrenciesById(ctx context.Context, m *Currencies) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Currencies{CurrencyId: m.CurrencyId}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.UpdateWithCtx(ctx, m); err == nil {
			observability.Logger(ctx).Info("database row updated", "entity", "currencies", "currency_id", v.CurrencyId, "rows", num)
		}
	}
	return
}

// DeleteCurrencies deletes Currencies by Id and returns error if
// the record to be deleted doesn't exist
func DeleteCurrencies(ctx context.Context, id int64) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Currencies{CurrencyId: id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.DeleteWithCtx(ctx, &Currencies{CurrencyId: id}); err == nil {
			observability.Logger(ctx).Info("database row deleted", "entity", "currencies", "currency_id", v.CurrencyId, "rows", num)
		}
	}
	return
}
