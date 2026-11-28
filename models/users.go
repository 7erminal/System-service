package models

import (
	"context"
	"time"

	"system_service/internal/observability"

	"github.com/beego/beego/v2/client/orm"
)

type Users struct {
	UserId        int64     `orm:"column(user_id);auto"`
	UserDetails   int64     `orm:"column(user_details_id);null"`
	ImagePath     string    `orm:"column(image_path);size(200);null"`
	UserType      int       `orm:"column(user_type);null"`
	FullName      string    `orm:"column(full_name);size(255)"`
	Username      string    `orm:"column(username);size(40);null"`
	Password      string    `orm:"column(password);size(255)"`
	Email         string    `orm:"column(email);size(255);null"`
	PhoneNumber   string    `orm:"column(phone_number);size(255);null"`
	Gender        string    `orm:"column(gender);size(10)"`
	Dob           time.Time `orm:"column(dob);type(datetime)"`
	Address       string    `orm:"column(address);size(255);null"`
	IdType        string    `orm:"column(id_type);size(5);null"`
	IdNumber      string    `orm:"column(id_number);size(100);null"`
	MaritalStatus string    `orm:"column(marital_status);size(20);null"`
	Active        int       `orm:"column(active);null"`
	Role          int64     `orm:"column(role);omitempty;null"`
	IsVerified    bool      `orm:"column(is_verified);null"`
	DateCreated   time.Time `orm:"column(date_created);type(datetime);null;auto_now_add"`
	DateModified  time.Time `orm:"column(date_modified);type(datetime);null"`
	CreatedBy     int       `orm:"column(created_by);null"`
	ModifiedBy    int       `orm:"column(modified_by);null"`
}

func (t *Users) TableName() string {
	return "users"
}

func init() {
	orm.RegisterModel(new(Users))
}

// AddUsers insert a new Users into database and returns
// last inserted Id on success.
func AddUsers(ctx context.Context, m *Users) (id int64, err error) {
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	id, err = o.InsertWithCtx(ctx, m)
	if err == nil {
		observability.Logger(ctx).Info("database row created", "entity", "users")
	}
	return
}

// GetUsersById retrieves Users by username. Returns error if
// Id doesn't exist
func GetUsersByUsername(ctx context.Context, username string) (v *Users, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Users{Email: username}
	if err = o.QueryTable(new(Users)).Filter("Email", username).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	} else if err = o.QueryTable(new(Users)).Filter("PhoneNumber", username).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	} else if err = o.QueryTable(new(Users)).Filter("Username", username).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}

	return nil, err
}

// GetUsersById retrieves Users by Id. Returns error if
// Id doesn't exist
func GetUsersById(ctx context.Context, id int64) (v *Users, err error) {
	ctx, cancel := observability.ReadContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v = &Users{UserId: id}
	if err = o.QueryTable(new(Users)).Filter("UserId", id).RelatedSel().OneWithCtx(ctx, v); err == nil {
		return v, nil
	}
	return nil, err
}

// UpdateUsers updates Users by Id and returns error if
// the record to be updated doesn't exist
func UpdateUsersById(ctx context.Context, m *Users) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Users{UserId: m.UserId}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.UpdateWithCtx(ctx, m); err == nil {
			observability.Logger(ctx).Info("database row updated", "entity", "users", "rows", num)
		}
	}
	return
}

// DeleteUsers deletes Users by Id and returns error if
// the record to be deleted doesn't exist
func DeleteUsers(ctx context.Context, id int64) (err error) {
	readCtx, readCancel := observability.ReadContext(ctx)
	defer readCancel()
	ctx, cancel := observability.WriteContext(ctx)
	defer cancel()
	o := orm.NewOrm()
	v := Users{UserId: id}
	// ascertain id exists in the database
	if err = o.ReadWithCtx(readCtx, &v); err == nil {
		var num int64
		if num, err = o.DeleteWithCtx(ctx, &Users{UserId: id}); err == nil {
			observability.Logger(ctx).Info("database row deleted", "entity", "users", "rows", num)
		}
	}
	return
}
