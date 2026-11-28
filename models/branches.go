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

type Branches struct {
	BranchId      int64      `orm:"auto"`
	Branch        string     `orm:"size(80);unique"`
	Country       *Countries `orm:"rel(fk);column(country_id)"`
	Location      string     `orm:"column(location)"`
	PhoneNumber   string     `orm:"column(phone_number)"`
	Active        int        `orm:"omitempty"`
	DateCreated   time.Time  `orm:"type(datetime);omitempty"`
	DateModified  time.Time  `orm:"type(datetime);omitempty"`
	CreatedBy     int        `orm:"omitempty"`
	ModifiedBy    int        `orm:"omitempty"`
	BranchManager *Users     `orm:"rel(fk);column(branch_manager);null"`
}

func init() {
	orm.RegisterModel(new(Branches))
}

// AddBranches insert a new Branches into database and returns
// last inserted Id on success.
func AddBranches(ctx context.Context, m *Branches) (id int64, err error) {
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	id, err = o.InsertWithCtx(ctx, m)
	if err == nil {
		observability.Logger(ctx).Info("database row created", "entity", "branches", "branch_id", id)
	}
	return
}

// GetBranchesById retrieves Branches by Id. Returns error if
// Id doesn't exist
func GetBranchesById(ctx context.Context, id int64) (v *Branches, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Branches{BranchId: id}
	if err = o.QueryTable(new(Branches)).Filter("BranchId", id).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetBranchesById retrieves Branches by Id. Returns error if
// Id doesn't exist
func GetBranchesByName(ctx context.Context, name string) (v *Branches, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Branches{Branch: name}
	if err = o.QueryTable(new(Branches)).Filter("Branch", name).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetAllBranches retrieves all Branches matches certain condition. Returns empty list if
// no records exist
func GetAllBranches(ctx context.Context, query map[string]string, fields []string, sortby []string, order []string,
	offset int64, limit int64) (ml []interface{}, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	qs := o.QueryTable(new(Branches))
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

	var l []Branches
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

// UpdateBranches updates Branches by Id and returns error if
// the record to be updated doesn't exist
func UpdateBranchesById(ctx context.Context, m *Branches) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Branches{BranchId: m.BranchId}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.UpdateWithCtx(ctx, m); err == nil {
			observability.Logger(ctx).Info("database row updated", "entity", "branches", "branch_id", v.BranchId, "rows", num)
		}
	}
	return
}

// DeleteBranches deletes Branches by Id and returns error if
// the record to be deleted doesn't exist
func DeleteBranches(ctx context.Context, id int64) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Branches{BranchId: id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.DeleteWithCtx(ctx, &Branches{BranchId: id}); err == nil {
			observability.Logger(ctx).Info("database row deleted", "entity", "branches", "branch_id", v.BranchId, "rows", num)
		}
	}
	return
}
