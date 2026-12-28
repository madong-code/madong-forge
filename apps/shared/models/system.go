// System-domain row structs for the auth and RBAC queries. Each struct maps
// its columns with `db` tags so db.Table(...).Get[T] scans them directly; the
// JSON shape handlers emit is built separately in the actions layer, matching
// the PHP models' appends and casts.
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

// AdminMain is one row of sys_admin_main: the per-admin main dept/post pair
// (the PHP AdminMain hasOne relation behind Admin::mainInfo).
type AdminMain struct {
	ID         int64      `db:"id" json:"id"`
	AdminID    int64      `db:"admin_id" json:"admin_id"`
	MainDeptID *int64     `db:"main_dept_id" json:"main_dept_id"`
	MainPostID *int64     `db:"main_post_id" json:"main_post_id"`
	CreatedAt  *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt  *Timestamp `db:"updated_at" json:"updated_at"`
}

// IsSuperAdmin reports the sys_admin.is_super flag.
func (a *Admin) IsSuperAdmin() bool { return a.IsSuper == 1 }

// Menu is one row of sys_menu.
type Menu struct {
	ID        int64      `db:"id" json:"id"`
	Pid       int64      `db:"pid" json:"pid"`
	Title     string     `db:"title" json:"title"`
	App       string     `db:"app" json:"app"`
	Source    string     `db:"source" json:"source"`
	Code      *string    `db:"code" json:"code"`
	Level     *string    `db:"level" json:"level"`
	Type      int64      `db:"type" json:"type"`
	Sort      int64      `db:"sort" json:"sort"`
	Path      *string    `db:"path" json:"path"`
	Component *string    `db:"component" json:"component"`
	Redirect  *string    `db:"redirect" json:"redirect"`
	Icon      *string    `db:"icon" json:"icon"`
	IsShow    int64      `db:"is_show" json:"is_show"`
	IsTab     int64      `db:"is_tab" json:"is_tab"`
	IsLink    int64      `db:"is_link" json:"is_link"`
	LinkURL   *string    `db:"link_url" json:"link_url"`
	Enabled   int64      `db:"enabled" json:"enabled"`
	OpenType  int64      `db:"open_type" json:"open_type"`
	IsCache   int64      `db:"is_cache" json:"is_cache"`
	IsSync    int64      `db:"is_sync" json:"is_sync"`
	IsAffix   int64      `db:"is_affix" json:"is_affix"`
	IsGlobal  int64      `db:"is_global" json:"is_global"`
	Variable  *string    `db:"variable" json:"variable"`
	CreatedAt *Timestamp `db:"created_at" json:"created_at"`
	CreatedBy *int64     `db:"created_by" json:"created_by"`
	UpdatedAt *Timestamp `db:"updated_at" json:"updated_at"`
	UpdatedBy *int64     `db:"updated_by" json:"updated_by"`
	DeletedAt *Timestamp `db:"deleted_at" json:"deleted_at"`
	Methods   string     `db:"methods" json:"methods"`
	IsFrame   *int64     `db:"is_frame" json:"is_frame"`
}

// Role is one row of sys_role.
type Role struct {
	ID           int64      `db:"id" json:"id"`
	Pid          int64      `db:"pid" json:"pid"`
	Name         *string    `db:"name" json:"name"`
	Code         *string    `db:"code" json:"code"`
	IsSuperAdmin int64      `db:"is_super_admin" json:"is_super_admin"`
	RoleType     *int64     `db:"role_type" json:"role_type"`
	DataScope    int64      `db:"data_scope" json:"data_scope"`
	Enabled      int64      `db:"enabled" json:"enabled"`
	Sort         int64      `db:"sort" json:"sort"`
	Remark       *string    `db:"remark" json:"remark"`
	CreatedBy    *int64     `db:"created_by" json:"created_by"`
	UpdatedBy    *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt    *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt    *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt    *Timestamp `db:"deleted_at" json:"deleted_at"`
}

// RoleMenu is one row of the sys_role_menu pivot.
type RoleMenu struct {
	RoleID int64 `db:"role_id" json:"role_id"`
	MenuID int64 `db:"menu_id" json:"menu_id"`
}

// RoleScopeDept is one row of the sys_role_scope_dept pivot.
type RoleScopeDept struct {
	RoleID int64 `db:"role_id" json:"role_id"`
	DeptID int64 `db:"dept_id" json:"dept_id"`
}

// AdminRole is one row of the sys_admin_role pivot.
type AdminRole struct {
	AdminID int64 `db:"admin_id" json:"admin_id"`
	RoleID  int64 `db:"role_id" json:"role_id"`
}

// AdminPost is one row of the sys_admin_post pivot.
type AdminPost struct {
	AdminID int64 `db:"admin_id" json:"admin_id"`
	PostID  int64 `db:"post_id" json:"post_id"`
}

// Dept is one row of sys_dept.
type Dept struct {
	ID           int64      `db:"id" json:"id"`
	Pid          *int64     `db:"pid" json:"pid"`
	Level        *string    `db:"level" json:"level"`
	Code         *string    `db:"code" json:"code"`
	Name         *string    `db:"name" json:"name"`
	MainLeaderID *string    `db:"main_leader_id" json:"main_leader_id"`
	Phone        *string    `db:"phone" json:"phone"`
	Enabled      int64      `db:"enabled" json:"enabled"`
	Sort         int64      `db:"sort" json:"sort"`
	CreatedBy    *int64     `db:"created_by" json:"created_by"`
	UpdatedBy    *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt    *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt    *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt    *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark       *string    `db:"remark" json:"remark"`
}

// Post is one row of sys_post.
type Post struct {
	ID        int64      `db:"id" json:"id"`
	DeptID    *int64     `db:"dept_id" json:"dept_id"`
	Code      string     `db:"code" json:"code"`
	Name      string     `db:"name" json:"name"`
	Sort      int64      `db:"sort" json:"sort"`
	Enabled   int64      `db:"enabled" json:"enabled"`
	CreatedBy *int64     `db:"created_by" json:"created_by"`
	UpdatedBy *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark    *string    `db:"remark" json:"remark"`
}

// Config is one row of sys_config.
type Config struct {
	ID        int64      `db:"id" json:"id"`
	Source    string     `db:"source" json:"source"`
	GroupCode *string    `db:"group_code" json:"group_code"`
	Code      string     `db:"code" json:"code"`
	Name      string     `db:"name" json:"name"`
	Content   *string    `db:"content" json:"content"`
	IsSys     int64      `db:"is_sys" json:"is_sys"`
	Enabled   int64      `db:"enabled" json:"enabled"`
	Sort      int64      `db:"sort" json:"sort"`
	CreatedAt *Timestamp `db:"created_at" json:"created_at"`
	CreatedBy *int64     `db:"created_by" json:"created_by"`
	UpdatedAt *Timestamp `db:"updated_at" json:"updated_at"`
	UpdatedBy *int64     `db:"updated_by" json:"updated_by"`
	DeletedAt *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark    *string    `db:"remark" json:"remark"`
}

// Dict is one row of sys_dict.
type Dict struct {
	ID          int64      `db:"id" json:"id"`
	GroupCode   *string    `db:"group_code" json:"group_code"`
	Name        *string    `db:"name" json:"name"`
	Code        *string    `db:"code" json:"code"`
	Sort        int64      `db:"sort" json:"sort"`
	DataType    int64      `db:"data_type" json:"data_type"`
	Description *string    `db:"description" json:"description"`
	Enabled     int64      `db:"enabled" json:"enabled"`
	CreatedBy   *int64     `db:"created_by" json:"created_by"`
	UpdatedBy   *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt   *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt   *Timestamp `db:"deleted_at" json:"deleted_at"`
}

// DictItem is one row of sys_dict_item.
type DictItem struct {
	ID         int64      `db:"id" json:"id"`
	DictID     *int64     `db:"dict_id" json:"dict_id"`
	Label      *string    `db:"label" json:"label"`
	Value      *string    `db:"value" json:"value"`
	Code       *string    `db:"code" json:"code"`
	Color      *string    `db:"color" json:"color"`
	OtherClass *string    `db:"other_class" json:"other_class"`
	Sort       int64      `db:"sort" json:"sort"`
	Enabled    int64      `db:"enabled" json:"enabled"`
	CreatedBy  *int64     `db:"created_by" json:"created_by"`
	UpdatedBy  *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt  *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt  *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt  *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark     *string    `db:"remark" json:"remark"`
}

// Upload is one row of sys_upload. The table has no deleted_at — the PHP
// Upload model carries no SoftDeletes trait and removeWithStorage
// hard-deletes both the row and the stored object.
type Upload struct {
	ID               int64      `db:"id" json:"id"`
	URL              *string    `db:"url" json:"url"`
	Size             *int64     `db:"size" json:"size"`
	SizeInfo         *string    `db:"size_info" json:"size_info"`
	Hash             *string    `db:"hash" json:"hash"`
	Filename         *string    `db:"filename" json:"filename"`
	OriginalFilename *string    `db:"original_filename" json:"original_filename"`
	BasePath         *string    `db:"base_path" json:"base_path"`
	Path             *string    `db:"path" json:"path"`
	Ext              *string    `db:"ext" json:"ext"`
	ContentType      *string    `db:"content_type" json:"content_type"`
	Platform         *string    `db:"platform" json:"platform"`
	Space            *string    `db:"space" json:"space"`
	Source           *string    `db:"source" json:"source"`
	ThURL            *string    `db:"th_url" json:"th_url"`
	ThFilename       *string    `db:"th_filename" json:"th_filename"`
	ThSize           *int64     `db:"th_size" json:"th_size"`
	ThSizeInfo       *string    `db:"th_size_info" json:"th_size_info"`
	ThContentType    *string    `db:"th_content_type" json:"th_content_type"`
	ObjectID         *string    `db:"object_id" json:"object_id"`
	ObjectType       *string    `db:"object_type" json:"object_type"`
	Attr             *string    `db:"attr" json:"attr"`
	CreatedAt        *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt        *Timestamp `db:"updated_at" json:"updated_at"`
	CreatedBy        *int64     `db:"created_by" json:"created_by"`
	UpdatedBy        *int64     `db:"updated_by" json:"updated_by"`
}

// LoginLog is one row of sys_login_log.
type LoginLog struct {
	ID         int64      `db:"id" json:"id"`
	UserID     *int64     `db:"user_id" json:"user_id"`
	App        *string    `db:"app" json:"app"`
	IP         *string    `db:"ip" json:"ip"`
	IPLocation *string    `db:"ip_location" json:"ip_location"`
	OS         *string    `db:"os" json:"os"`
	Browser    *string    `db:"browser" json:"browser"`
	Status     int64      `db:"status" json:"status"`
	Message    *string    `db:"message" json:"message"`
	LoginTime  *int64     `db:"login_time" json:"login_time"`
	Key        *string    `db:"key" json:"key"`
	CreatedAt  *Timestamp `db:"created_at" json:"created_at"`
	ExpiresAt  *int64     `db:"expires_at" json:"expires_at"`
	UpdatedAt  *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt  *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark     *string    `db:"remark" json:"remark"`
}
