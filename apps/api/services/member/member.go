// Package member implements the front-end member profile, balance, points
// and sign-in services ported from PHP app/service/api/member.
package member

import (
	"bytes"
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	svcmember "madong/apps/admin/services/member"
	"madong/apps/api/services"
	svcauth "madong/apps/api/services/auth"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

const (
	tableMember  = "member"
	tableAddress = "member_address"
	tableBill    = "member_bill"
	tablePoints  = "member_points"
	tableSign    = "member_sign"
	tableLevel   = "member_level"
)

// CurrentMember resolves the authenticated member row from the JWT claims.
func CurrentMember(ctx context.Context, id string) (*svcmember.MemberRow, error) {
	if id == "" {
		return nil, services.NewError(401, "用户凭证失效请重新登录")
	}
	uid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, services.NewError(401, "用户凭证失效请重新登录")
	}
	m, err := svcmember.FindMember(ctx, uid)
	if err != nil || m == nil {
		return nil, services.NewError(401, "用户凭证失效请重新登录")
	}
	return m, nil
}

// Profile returns the member's public row plus permission codes.
func Profile(ctx context.Context, id string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	data := map[string]any{
		"id":               strconv.FormatInt(m.ID, 10),
		"username":         m.Username,
		"nickname":         deref(m.Nickname),
		"avatar":           deref(m.Avatar),
		"phone":            deref(m.Phone),
		"email":            deref(m.Email),
		"level_id":         m.LevelID,
		"points":           m.Points,
		"balance":          m.Balance,
		"gender":           m.Gender,
		"birthday":         m.BirthdayRaw,
		"last_login_time":  m.LastLoginTime,
		"last_active_time": m.LastActiveTime,
		"last_login_ip":    deref(m.LastLoginIP),
		"login_count":      m.LoginCount,
		"enabled":          m.Enabled,
		"bio":              deref(m.Bio),
		"created_at":       m.CreatedAt,
		"updated_at":       m.UpdatedAt,
	}
	data["permissions"] = svcauth.MemberPermissions(ctx, m.ID)
	return data, nil
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// UpdateInfo applies the whitelisted profile fields.
func UpdateInfo(ctx context.Context, id string, in map[string]any) error {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return err
	}
	values := db.Values{}
	if _, ok := in["nickname"]; ok {
		values["nickname"] = nullable(strings.TrimSpace(svcauth.Strings(in, "nickname")))
	}
	if _, ok := in["avatar"]; ok {
		values["avatar"] = nullable(strings.TrimSpace(svcauth.Strings(in, "avatar")))
	}
	if _, ok := in["gender"]; ok {
		values["gender"] = svcauth.Int64(in, "gender")
	}
	if v, ok := in["birthday"]; ok {
		if v == nil || svcauth.Strings(in, "birthday") == "" {
			values["birthday"] = nil
		} else if ts := svcauth.Int64(in, "birthday"); ts > 0 {
			values["birthday"] = ts
		} else {
			t, err := time.Parse("2006-01-02", svcauth.Strings(in, "birthday"))
			if err == nil {
				values["birthday"] = t.Unix()
			}
		}
	}
	if _, ok := in["bio"]; ok {
		values["bio"] = nullable(svcauth.Strings(in, "bio"))
	}
	if len(values) == 0 {
		return services.NewError(400, "没有可更新的数据")
	}
	values["updated_at"] = time.Now().Unix()
	_, err = db.Table(tableMember).WhereEq("id", m.ID).Update(ctx, values)
	return err
}

// BindPhone updates the member's phone after verifying the SMS code.
func BindPhone(ctx context.Context, id, phone, code string) error {
	if phone == "" || code == "" {
		return services.NewError(400, "手机号和验证码不能为空")
	}
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return err
	}
	if err := svcauth.VerifySmsCode(ctx, phone, code); err != nil {
		return err
	}
	exists, err := db.Table(tableMember).WhereNull("deleted_at").WhereEq("phone", phone).WhereNe("id", m.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return services.NewError(400, "手机号已被其他用户绑定")
	}
	_, err = db.Table(tableMember).WhereEq("id", m.ID).Update(ctx, db.Values{"phone": phone, "updated_at": time.Now().Unix()})
	return err
}

// ChangePassword validates the old password and stores a bcrypt hash.
func ChangePassword(ctx context.Context, id, oldPassword, newPassword string) error {
	if oldPassword == "" || newPassword == "" {
		return services.NewError(400, "旧密码和新密码不能为空")
	}
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(m.Password), []byte(oldPassword)) != nil {
		return services.NewError(400, "旧密码错误")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = db.Table(tableMember).WhereEq("id", m.ID).Update(ctx, db.Values{"password": string(hash), "updated_at": time.Now().Unix()})
	return err
}

// UpdateEmail updates the member's email after verifying the emailed code.
func UpdateEmail(ctx context.Context, id, email, code string) error {
	if email == "" || code == "" {
		return services.NewError(400, "邮箱和验证码不能为空")
	}
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return err
	}
	if err := svcauth.VerifyEmailCode(ctx, email, code); err != nil {
		return err
	}
	exists, err := db.Table(tableMember).WhereNull("deleted_at").WhereEq("email", email).WhereNe("id", m.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return services.NewError(400, "邮箱已被其他用户绑定")
	}
	_, err = db.Table(tableMember).WhereEq("id", m.ID).Update(ctx, db.Values{"email": email, "updated_at": time.Now().Unix()})
	return err
}

type addressRow struct {
	ID        int64   `db:"id" json:"id"`
	MemberID  int64   `db:"member_id" json:"member_id"`
	Name      string  `db:"name" json:"name"`
	Phone     string  `db:"phone" json:"phone"`
	Province  string  `db:"province" json:"province"`
	City      string  `db:"city" json:"city"`
	District  string  `db:"district" json:"district"`
	Address   string  `db:"address" json:"address"`
	Zipcode   *string `db:"zipcode" json:"zipcode"`
	IsDefault int64   `db:"is_default" json:"is_default"`
	Enabled   int64   `db:"enabled" json:"enabled"`
	CreatedAt *int64  `db:"created_at" json:"created_at"`
	UpdatedAt *int64  `db:"updated_at" json:"updated_at"`
}

// AddressList returns the member's enabled addresses.
func AddressList(ctx context.Context, id string) ([]addressRow, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	return db.Table(tableAddress).WhereEq("member_id", m.ID).WhereEq("enabled", 1).
		OrderByDesc("is_default").OrderByDesc("id").Get[addressRow](ctx)
}

// CreateAddress inserts one address, clearing other defaults when requested.
func CreateAddress(ctx context.Context, id string, in map[string]any) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	name, phone := svcauth.Strings(in, "name"), svcauth.Strings(in, "phone")
	province, city := svcauth.Strings(in, "province"), svcauth.Strings(in, "city")
	district, address := svcauth.Strings(in, "district"), svcauth.Strings(in, "address")
	if name == "" || phone == "" || province == "" || city == "" || district == "" || address == "" {
		return nil, services.NewError(400, "请填写完整的地址信息")
	}
	isDefault := int64(0)
	if truthy(in["is_default"]) {
		isDefault = 1
		_, _ = db.Table(tableAddress).WhereEq("member_id", m.ID).Update(ctx, db.Values{"is_default": 0})
	}
	now := time.Now().Unix()
	rowID := snowflake.Next()
	err = db.Table(tableAddress).Insert(ctx, db.Values{
		"id": rowID, "member_id": m.ID, "name": name, "phone": phone,
		"province": province, "city": city, "district": district, "address": address,
		"zipcode": nullable(svcauth.Strings(in, "zipcode")), "is_default": isDefault,
		"enabled": 1, "created_at": now, "updated_at": now,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": strconv.FormatInt(rowID, 10)}, nil
}

// UpdateAddress applies the whitelisted address fields.
func UpdateAddress(ctx context.Context, id, addressID string, in map[string]any) error {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return err
	}
	aid, err := strconv.ParseInt(addressID, 10, 64)
	if err != nil {
		return services.NewError(404, "地址不存在")
	}
	exists, err := db.Table(tableAddress).WhereEq("id", aid).WhereEq("member_id", m.ID).WhereEq("enabled", 1).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return services.NewError(404, "地址不存在")
	}
	values := db.Values{}
	for _, field := range []string{"name", "phone", "province", "city", "district", "address", "zipcode"} {
		if v, ok := in[field]; ok && v != nil {
			values[field] = nullable(svcauth.Strings(in, field))
		}
	}
	if v, ok := in["is_default"]; ok {
		isDefault := int64(0)
		if truthy(v) {
			isDefault = 1
			_, _ = db.Table(tableAddress).WhereEq("member_id", m.ID).WhereNe("id", aid).Update(ctx, db.Values{"is_default": 0})
		}
		values["is_default"] = isDefault
	}
	if len(values) == 0 {
		return services.NewError(400, "没有可更新的数据")
	}
	values["updated_at"] = time.Now().Unix()
	_, err = db.Table(tableAddress).WhereEq("id", aid).WhereEq("member_id", m.ID).Update(ctx, values)
	return err
}

// DeleteAddress soft-deletes one address.
func DeleteAddress(ctx context.Context, id, addressID string) error {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return err
	}
	aid, err := strconv.ParseInt(addressID, 10, 64)
	if err != nil {
		return services.NewError(404, "地址不存在")
	}
	exists, err := db.Table(tableAddress).WhereEq("id", aid).WhereEq("member_id", m.ID).WhereEq("enabled", 1).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return services.NewError(404, "地址不存在")
	}
	_, err = db.Table(tableAddress).WhereEq("id", aid).Update(ctx, db.Values{"enabled": 0, "updated_at": time.Now().Unix()})
	return err
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "1" || x == "true" || x == "on" || x == "yes"
	default:
		return svcauth.Int64(map[string]any{"v": v}, "v") != 0
	}
}

type billRow struct {
	ID          int64   `db:"id" json:"id"`
	MemberID    int64   `db:"member_id" json:"member_id"`
	Type        int64   `db:"type" json:"type"`
	Category    int64   `db:"category" json:"category"`
	Amount      *string `db:"amount" json:"amount"`
	Balance     *string `db:"balance" json:"balance"`
	Description *string `db:"description" json:"description"`
	OrderSn     *string `db:"order_sn" json:"order_sn"`
	Status      int64   `db:"status" json:"status"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
}

func billToMap(row billRow) map[string]any {
	raw, err := json.Marshal(row)
	if err != nil {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	out := map[string]any{}
	if dec.Decode(&out) != nil {
		return map[string]any{}
	}
	return out
}

// BalanceRecords returns member_bill rows with pagination and filters.
func BalanceRecords(ctx context.Context, id string, in map[string]any) (map[string]any, error) {
	if _, err := CurrentMember(ctx, id); err != nil {
		return nil, err
	}
	page, limit := int64(1), int64(10)
	if v := svcauth.Int64(in, "page"); v > 0 {
		page = v
	}
	if v := svcauth.Int64(in, "limit"); v > 0 {
		limit = v
	}
	if limit > 100 {
		limit = 100
	}
	q := db.Table(tableBill).WhereEq("member_id", id)
	if v := svcauth.Int64(in, "type"); v > 0 {
		q = q.WhereEq("type", v)
	}
	if v := svcauth.Int64(in, "category"); v > 0 {
		q = q.WhereEq("category", v)
	}
	if v := svcauth.Int64(in, "status"); v > 0 {
		q = q.WhereEq("status", v)
	}
	if start := svcauth.Strings(in, "start_date"); start != "" {
		if len(start) == 10 {
			start += " 00:00:00"
		}
		q = q.WhereGe("created_at", parseDate(start))
	}
	if end := svcauth.Strings(in, "end_date"); end != "" {
		if len(end) == 10 {
			end += " 23:59:59"
		}
		q = q.WhereLe("created_at", parseDate(end))
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.OrderByDesc("created_at").Offset(int((page - 1) * limit)).Limit(int(limit)).Get[billRow](ctx)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, billToMap(row))
	}
	return map[string]any{"items": items, "total": total, "page": page, "limit": limit}, nil
}

func parseDate(value string) int64 {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t.Unix()
		}
	}
	return 0
}
