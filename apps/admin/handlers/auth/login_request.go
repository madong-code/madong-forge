package auth

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// Login is the typed request body of POST /auth/login. It intentionally stays
// separate from any DB model struct so no field can mass-assign into a row.
type LoginInput struct {
	UserName    string `json:"user_name"`
	Password    string `json:"password"`
	MobilePhone string `json:"mobile_phone"`
	Code        string `json:"code"`
	UUID        string `json:"uuid"`
	Type        string `json:"type"`
	GrantType   string `json:"grant_type"`
	KeyID       string `json:"key_id"`
}

// Rules documents the input constraints for the login endpoint. The controller
// runs validation through envelope.Fail to keep the /adminapi response shape.
func (f *LoginInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UserName, rule.Max(64)),
		rule.Field(&f.Password, rule.Max(512)),
		rule.Field(&f.MobilePhone, rule.Max(32)),
		rule.Field(&f.Code, rule.Max(32)),
		rule.Field(&f.UUID, rule.Max(128)),
		rule.Field(&f.Type, rule.Max(32)),
		rule.Field(&f.GrantType, rule.Max(32)),
	)
}
