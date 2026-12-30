package models

// Admin is one row of sys_admin.
type Admin struct {
	ID             int64      `db:"id" json:"id"`
	UserName       string     `db:"user_name" json:"user_name"`
	RealName       *string    `db:"real_name" json:"real_name"`
	NickName       *string    `db:"nick_name" json:"nick_name"`
	Password       string     `db:"password" json:"-"`
	IsSuper        int64      `db:"is_super" json:"is_super"`
	MobilePhone    *string    `db:"mobile_phone" json:"mobile_phone"`
	Email          *string    `db:"email" json:"email"`
	Avatar         *string    `db:"avatar" json:"avatar"`
	Signed         *string    `db:"signed" json:"signed"`
	Dashboard      *string    `db:"dashboard" json:"dashboard"`
	DeptID         *int64     `db:"dept_id" json:"dept_id"`
	Enabled        int64      `db:"enabled" json:"enabled"`
	LoginIP        *string    `db:"login_ip" json:"login_ip"`
	LoginTime      *int64     `db:"login_time" json:"login_time"`
	BackendSetting *string    `db:"backend_setting" json:"-"`
	CreatedBy      *int64     `db:"created_by" json:"created_by"`
	UpdatedBy      *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt      *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt      *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt      *Timestamp `db:"deleted_at" json:"deleted_at"`
	Sex            int64      `db:"sex" json:"sex"`
	Remark         *string    `db:"remark" json:"remark"`
	Birthday       *string    `db:"birthday" json:"birthday"`
	Tel            *string    `db:"tel" json:"tel"`
	IsLocked       int64      `db:"is_locked" json:"is_locked"`
}

func (a *Admin) IsSuperAdmin() bool { return a.IsSuper == 1 }
