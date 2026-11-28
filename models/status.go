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

type Status struct {
	Active       int       `orm:"column(active);null"`
	CreatedBy    int       `orm:"column(created_by);null"`
	DateCreated  time.Time `orm:"column(date_created);type(datetime);null;auto_now_add"`
	DateModified time.Time `orm:"column(date_modified);type(datetime);null"`
	ModifiedBy   int       `orm:"column(modified_by);null"`
	Status       string    `orm:"column(status);size(128)"`
	StatusCode   string    `orm:"column(status_code);size(128)"`
	StatusId     int64     `orm:"column(status_id);auto"`
}

func (t *Status) TableName() string {
	return "status"
}

func init() {
	orm.RegisterModel(new(Status))
}

// AddStatus insert a new Status into database and returns
// last inserted Id on success.
func AddStatus(ctx context.Context, m *Status) (id int64, err error) {
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	id, err = o.InsertWithCtx(ctx, m)
	if err == nil {
		observability.Logger(ctx).Info("database row created", "entity", "status", "status_id", id)
	}
	return
}

// GetStatusById retrieves Status by Id. Returns error if
// Id doesn't exist
func GetStatusById(ctx context.Context, id int64) (v *Status, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Status{StatusId: id}
	if err = o.ReadWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetAllStatus retrieves all Status matches certain condition. Returns empty list if
// no records exist
func GetAllStatus(ctx context.Context, query map[string]string, fields []string, sortby []string, order []string,
	offset int64, limit int64) (ml []interface{}, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	qs := o.QueryTable(new(Status))
	// query k=v
	for k, v := range query {
		// rewrite dot-notation to Object__Attribute
		k = strings.Replace(k, ".", "__", -1)
		if strings.Contains(k, "isnull") {
			qs = qs.Filter(k, (v == "true" || v == "1"))
		} else {
			qs = qs.Filter(k, v)
		}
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

	var l []Status
	qs = qs.OrderBy(sortFields...)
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

// UpdateStatus updates Status by Id and returns error if
// the record to be updated doesn't exist
func UpdateStatusById(ctx context.Context, m *Status) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Status{StatusId: m.StatusId}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.UpdateWithCtx(ctx, m); err == nil {
			observability.Logger(ctx).Info("database row updated", "entity", "status", "status_id", v.StatusId, "rows", num)
		}
	}
	return
}

// DeleteStatus deletes Status by Id and returns error if
// the record to be deleted doesn't exist
func DeleteStatus(ctx context.Context, id int64) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Status{StatusId: id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.DeleteWithCtx(ctx, &Status{StatusId: id}); err == nil {
			observability.Logger(ctx).Info("database row deleted", "entity", "status", "status_id", v.StatusId, "rows", num)
		}
	}
	return
}
