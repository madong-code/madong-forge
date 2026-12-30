package models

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
