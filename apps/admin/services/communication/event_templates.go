package communication

import (
	"strings"
)

// buildEventTemplates returns the framework built-in static templates ported
// from the PHP email/sms template declaration files:
//   - email/verification_code.php (auth.email_verification)
//   - email/auth_scenes.php (register/login/third_party_register/reset_password/update_email)
//   - sms/auth_scenes.php (register/login/third_party_register)
//   - sms/dypns_scenes.php (dypns.sms.* 100001..100005)
func buildEventTemplates() []MessageTemplate {
	templates := []MessageTemplate{
		{
			Channel: ChannelEmail, Code: "auth.email_verification", Source: "system",
			Origin: "event", Managed: false, Priority: 100, Enabled: true, Extra: map[string]any{},
			Subject: stringPtr("{site_name}{scene_subject}"), Title: stringPtr("{site_name}{scene_subject}"),
			Content: stringPtr(verificationCodeEmailContent),
		},
		{
			Channel: ChannelEmail, Code: "register", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Subject: stringPtr("{site_name}会员注册验证码"), Title: stringPtr("会员注册验证码"),
			Content: stringPtr(emailRegisterContent),
		},
		{
			Channel: ChannelEmail, Code: "login", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Subject: stringPtr("{site_name}会员登录验证码"), Title: stringPtr("会员登录验证码"),
			Content: stringPtr(emailLoginContent),
		},
		{
			Channel: ChannelEmail, Code: "third_party_register", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Subject: stringPtr("{site_name}第三方账号注册绑定验证码"), Title: stringPtr("第三方登录注册绑定验证码"),
			Content: stringPtr(emailThirdPartyContent),
		},
		{
			Channel: ChannelEmail, Code: "reset_password", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Subject: stringPtr("{site_name}密码重置验证码"), Title: stringPtr("密码重置验证码"),
			Content: stringPtr(emailResetContent),
		},
		{
			Channel: ChannelEmail, Code: "update_email", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Subject: stringPtr("{site_name}邮箱修改验证码"), Title: stringPtr("邮箱修改验证码"),
			Content: stringPtr(emailUpdateEmailContent),
		},
		{
			Channel: ChannelSMS, Code: "register", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Title: stringPtr("会员注册短信验证码"), TemplateID: stringPtr("SMS_AUTH_REGISTER"),
			Content: stringPtr("注册验证码：{code}，有效期5分钟，请勿透露给任何第三方。"),
		},
		{
			Channel: ChannelSMS, Code: "login", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Title: stringPtr("会员登录短信验证码"), TemplateID: stringPtr("SMS_AUTH_MEMBER_LOGIN"),
			Content: stringPtr("会员登录验证码：{code}，有效期5分钟，请勿透露给任何第三方。"),
		},
		{
			Channel: ChannelSMS, Code: "third_party_register", Source: "system",
			Origin: "event", Managed: false, Priority: 50, Enabled: true, Extra: map[string]any{},
			Title: stringPtr("第三方登录短信验证码"), TemplateID: stringPtr("SMS_AUTH_THIRD_PARTY_LOGIN"),
			Content: stringPtr("第三方账号注册绑定验证码：{code}，有效期5分钟，请勿透露给任何第三方。"),
		},
	}

	dypns := []struct {
		code       string
		title      string
		templateID string
		content    string
	}{
		{
			code: "dypns.sms.login", title: "登录/注册模板", templateID: "100001",
			content: "您的验证码为${code}，尊敬的客户，以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		},
		{
			code: "dypns.sms.update_phone", title: "修改绑定手机号模板", templateID: "100002",
			content: "尊敬的客户，您正在进行修改手机号操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		},
		{
			code: "dypns.sms.reset_password", title: "重置密码模板", templateID: "100003",
			content: "尊敬的客户，您正在进行重置密码操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		},
		{
			code: "dypns.sms.bind_mobile", title: "绑定新手机号模板", templateID: "100004",
			content: "尊敬的客户，您正在进行绑定新手机号操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		},
		{
			code: "dypns.sms.verify_bind_mobile", title: "验证绑定手机号模板", templateID: "100005",
			content: "尊敬的客户，您正在进行验证绑定手机号操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		},
	}
	for _, item := range dypns {
		templates = append(templates, MessageTemplate{
			Channel: ChannelSMS, Code: item.code, Source: "system",
			Origin: "event", Managed: false, Priority: 40, Enabled: true,
			Title: stringPtr(item.title), TemplateID: stringPtr(item.templateID),
			Content: stringPtr(item.content),
			Extra:   map[string]any{"gateway": "dypns"},
		})
	}
	return templates
}

// --- verification_code.php email content ---

var verificationCodeEmailContent = buildVerificationCodeEmailContent()

func buildVerificationCodeEmailContent() string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{scene_heading}</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif; line-height: 1.6; color: #333333; background-color: #f5f5f5; margin: 0; padding: 20px; }
        .email-container { max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 4px; box-shadow: 0 1px 3px rgba(0, 0, 0, 0.1); overflow: hidden; }
        .email-header { background-color: #f8f9fa; padding: 30px 40px; border-bottom: 1px solid #e9ecef; }
        .email-header h1 { margin: 0; font-size: 20px; font-weight: 600; color: #2c3e50; }
        .email-body { padding: 40px; }
        .greeting { font-size: 16px; margin-bottom: 20px; color: #333333; }
        .message { font-size: 14px; margin-bottom: 30px; line-height: 1.6; color: #555555; }
        .code-section { background-color: #f8f9fa; border-left: 4px solid #4a90e2; padding: 20px; margin-bottom: 30px; border-radius: 0 4px 4px 0; }
        .code-label { font-size: 14px; color: #666666; margin-bottom: 10px; font-weight: 500; }
        .code { font-size: 28px; font-weight: 700; color: #2c3e50; font-family: 'Courier New', monospace; letter-spacing: 2px; }
        .expiry-notice { font-size: 12px; color: #999999; margin-top: 10px; }
        .security-tip { background-color: #e8f4f8; padding: 15px; border-radius: 4px; margin-bottom: 30px; }
        .security-tip h3 { margin: 0 0 10px 0; font-size: 14px; font-weight: 600; color: #2c3e50; }
        .security-tip ul { margin: 0; padding-left: 20px; font-size: 12px; color: #666666; line-height: 1.5; }
        .email-footer { background-color: #f8f9fa; padding: 30px 40px; border-top: 1px solid #e9ecef; font-size: 12px; color: #999999; }
        .site-name { font-weight: 600; color: #4a90e2; }
    </style>
</head>
<body>
    <div class="email-container">
        <div class="email-header">
            <h1>{scene_heading}</h1>
        </div>
        <div class="email-body">
            <div class="greeting">尊敬的 {nickname}，</div>
            <div class="message">
                {raw_message_text}
            </div>
            <div class="code-section">
                <div class="code-label">验证码</div>
                <div class="code">{code}</div>
                <div class="expiry-notice">验证码有效期为 5 分钟</div>
            </div>
            <div class="security-tip">
                <h3>安全提示</h3>
                <ul>
                    {raw_tips_html}
                </ul>
            </div>
        </div>
        <div class="email-footer">
            <p>此邮件由 <span class="site-name">{site_name}</span> 系统自动发送，请勿直接回复</p>
            <p>© {year} {site_name}. All rights reserved.</p>
        </div>
    </div>
</body>
</html>`)
	return b.String()
}

var emailRegisterContent = `<div style="max-width:600px;margin:0 auto;padding:32px;font-family:Arial,'Microsoft YaHei',sans-serif;color:#333;">
    <p>尊敬的 {nickname}，</p>
    <p>您正在注册 {site_name}，请使用以下验证码完成邮箱验证：</p>
    <p style="font-size:28px;font-weight:700;letter-spacing:2px;">{code}</p>
    <p>验证码有效期为 5 分钟，请勿透露给任何第三方。如非本人操作，请忽略此邮件。</p>
    <p style="color:#999;font-size:12px;">© {year} {site_name}</p>
</div>`

var emailLoginContent = `<div style="max-width:600px;margin:0 auto;padding:32px;font-family:Arial,'Microsoft YaHei',sans-serif;color:#333;">
    <p>尊敬的 {nickname}，</p>
    <p>您正在登录 {site_name}，本次登录验证码为：</p>
    <p style="font-size:28px;font-weight:700;letter-spacing:2px;">{code}</p>
    <p>验证码有效期为 5 分钟，请勿透露给任何第三方。如非本人操作，请忽略此邮件。</p>
    <p style="color:#999;font-size:12px;">© {year} {site_name}</p>
</div>`

var emailThirdPartyContent = `<div style="max-width:600px;margin:0 auto;padding:32px;font-family:Arial,'Microsoft YaHei',sans-serif;color:#333;">
    <p>尊敬的 {nickname}，</p>
    <p>您正在完成 {site_name} 第三方账号注册绑定，请使用以下验证码确认邮箱：</p>
    <p style="font-size:28px;font-weight:700;letter-spacing:2px;">{code}</p>
    <p>验证码有效期为 5 分钟，请勿透露给任何第三方。如非本人操作，请忽略此邮件。</p>
    <p style="color:#999;font-size:12px;">© {year} {site_name}</p>
</div>`

var emailResetContent = `<div style="max-width:600px;margin:0 auto;padding:32px;font-family:Arial,'Microsoft YaHei',sans-serif;color:#333;">
    <p>尊敬的 {nickname}，</p>
    <p>您正在请求重置 {site_name} 账户的密码，请使用以下验证码完成身份验证：</p>
    <p style="font-size:28px;font-weight:700;letter-spacing:2px;">{code}</p>
    <p>验证码有效期为 5 分钟，请勿透露给任何第三方。如非本人操作，请忽略此邮件。</p>
    <p style="color:#999;font-size:12px;">© {year} {site_name}</p>
</div>`

var emailUpdateEmailContent = `<div style="max-width:600px;margin:0 auto;padding:32px;font-family:Arial,'Microsoft YaHei',sans-serif;color:#333;">
    <p>尊敬的 {nickname}，</p>
    <p>您正在修改 {site_name} 账户的绑定邮箱，请使用以下验证码确认新邮箱：</p>
    <p style="font-size:28px;font-weight:700;letter-spacing:2px;">{code}</p>
    <p>验证码有效期为 5 分钟，请勿透露给任何第三方。如非本人操作，请忽略此邮件。</p>
    <p style="color:#999;font-size:12px;">© {year} {site_name}</p>
</div>`
