package communication

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAliyunPercentEncodeAndSignature(t *testing.T) {
	if got := aliyunPercentEncode("测试签名"); got != "%E6%B5%8B%E8%AF%95%E7%AD%BE%E5%90%8D" {
		t.Errorf("aliyunPercentEncode(中文) = %q", got)
	}
	if got := aliyunPercentEncode("a b*c~d"); got != "a%20b%2Ac~d" {
		t.Errorf("aliyunPercentEncode = %q", got)
	}

	// Vector computed with PHP: ksort + rawurlencode + HMAC-SHA1(secret+"&")
	// over "POST&%2F&" + encoded query.
	params := map[string]string{
		"Action": "SendSms", "Version": "2017-05-25", "RegionId": "cn-hangzhou",
		"AccessKeyId": "test-ak", "Timestamp": "2026-01-02T03:04:05Z",
		"SignatureMethod": "HMAC-SHA1", "SignatureVersion": "1.0", "SignatureNonce": "abcd1234",
		"PhoneNumbers": "13800138000", "SignName": "测试签名",
		"TemplateCode": "SMS_10001", "TemplateParam": `{"code":"123456"}`,
	}
	signed := aliyunSign(params, "test-sk")
	if !strings.HasSuffix(signed, "&Signature=wavJHaBUQTIYA2FRIUNkTwHyaRg%3D") {
		t.Errorf("unexpected signature suffix: %s", signed)
	}
}

func TestParseAliyunResponseFallsBackToXML(t *testing.T) {
	xmlBody := `<?xml version="1.0"?><ErrorResponse><Error><Code>InvalidAccessKeyId.NotFound</Code><Message>Specified access key is not found.</Message></Error></ErrorResponse>`
	parsed := parseAliyunResponse(xmlBody)
	if Stringify(parsed["Message"]) == "" {
		t.Errorf("xml fallback produced no message: %v", parsed)
	}
	jsonParsed := parseAliyunResponse(`{"Code":"OK","Message":"OK"}`)
	if Stringify(jsonParsed["Code"]) != "OK" {
		t.Errorf("json response parse failed: %v", jsonParsed)
	}
}

func TestSendDysms(t *testing.T) {
	var got url.Values
	var gotMethod, gotContentType, gotSecret string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got, _ = url.ParseQuery(string(body))
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		// Recompute the signature over every parameter except Signature.
		unsigned := map[string]string{}
		for key := range got {
			if key != "Signature" {
				unsigned[key] = got.Get(key)
			}
		}
		gotSecret = aliyunSign(unsigned, "test-sk")
		if got.Get("TemplateCode") == "SMS_10001" {
			_, _ = w.Write([]byte(`{"Code":"OK","Message":"OK","BizId":"biz-1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"Code":"isv.BUSINESS_LIMIT_CONTROL","Message":"触发分钟级流控"}`))
	}))
	defer server.Close()
	t.Setenv("ALIYUN_SMS_ENDPOINT", server.URL+"/")
	t.Setenv("SMS_DRIVER", "")

	config := map[string]any{
		"access_key": "test-ak", "secret_key": "test-sk", "sign_name": "测试签名",
	}
	result, err := SendDysms(context.Background(), config, "13800138000", "SMS_10001", map[string]any{"code": "123456"})
	if err != nil {
		t.Fatalf("SendDysms: %v", err)
	}
	if Stringify(result["Code"]) != "OK" {
		t.Errorf("result = %v", result)
	}
	if gotMethod != http.MethodPost || gotContentType != "application/x-www-form-urlencoded" {
		t.Errorf("request method=%s content-type=%s", gotMethod, gotContentType)
	}
	if got.Get("Action") != "SendSms" || got.Get("Version") != "2017-05-25" {
		t.Errorf("action/version = %q/%q", got.Get("Action"), got.Get("Version"))
	}
	if got.Get("PhoneNumbers") != "13800138000" || got.Get("SignName") != "测试签名" || got.Get("TemplateCode") != "SMS_10001" {
		t.Errorf("business params = %v", got)
	}
	if got.Get("TemplateParam") != `{"code":"123456"}` {
		t.Errorf("TemplateParam = %q", got.Get("TemplateParam"))
	}
	if got.Get("AccessKeyId") != "test-ak" || got.Get("SignatureNonce") == "" {
		t.Errorf("common params missing: %v", got)
	}
	if !strings.HasSuffix(gotSecret, "&Signature="+aliyunPercentEncode(got.Get("Signature"))) {
		t.Errorf("signature mismatch: sent=%q recomputed=%q", got.Get("Signature"), gotSecret)
	}

	// Failure response surfaces the operator Message.
	if _, err := SendDysms(context.Background(), config, "13800138000", "", map[string]any{}); err == nil || err.Error() != "触发分钟级流控" {
		t.Errorf("expected operator message error, got %v", err)
	}

	// Missing credentials fail before any request.
	if _, err := SendDysms(context.Background(), map[string]any{}, "13800138000", "SMS_10001", nil); err == nil ||
		err.Error() != "短信配置不完整：access_key/secret_key/sign_name" {
		t.Errorf("expected config error, got %v", err)
	}
}

func TestSendDypns(t *testing.T) {
	var got url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got, _ = url.ParseQuery(string(body))
		if got.Get("TemplateCode") == "100001" {
			_, _ = w.Write([]byte(`{"Code":"OK","Message":"OK"}`))
			return
		}
		_, _ = w.Write([]byte(`{"Code":"isv.MOBILE_NUMBER_ILLEGAL","Message":"签名或者模版无效"}`))
	}))
	defer server.Close()
	t.Setenv("ALIYUN_DYPNS_ENDPOINT", server.URL+"/")
	t.Setenv("SMS_DRIVER", "")

	// dypns_sign_name / dypns_template_code fall back to sign_name / template_code.
	config := map[string]any{
		"access_key": "test-ak", "secret_key": "test-sk",
		"sign_name": "测试签名", "template_code": "100001",
	}
	if _, err := SendDypns(context.Background(), config, "13800138000", "123456", 10, ""); err != nil {
		t.Fatalf("SendDypns: %v", err)
	}
	if got.Get("Action") != "SendSmsVerifyCode" || got.Get("Version") != "2017-05-25" {
		t.Errorf("action/version = %q/%q", got.Get("Action"), got.Get("Version"))
	}
	if got.Get("PhoneNumber") != "13800138000" || got.Get("CountryCode") != "86" {
		t.Errorf("phone params = %v", got)
	}
	if got.Get("SignName") != "测试签名" || got.Get("TemplateCode") != "100001" {
		t.Errorf("sign/template = %q/%q", got.Get("SignName"), got.Get("TemplateCode"))
	}
	if got.Get("TemplateParam") != `{"code":"123456","min":"10"}` {
		t.Errorf("TemplateParam = %q", got.Get("TemplateParam"))
	}
	if got.Get("CodeType") != "1" || got.Get("CodeLength") != "6" || got.Get("ValidTime") != "600" ||
		got.Get("Interval") != "60" || got.Get("DuplicatePolicy") != "1" || got.Get("ReturnVerifyCode") != "false" {
		t.Errorf("verify code params = %v", got)
	}

	// Missing required keys.
	if _, err := SendDypns(context.Background(), map[string]any{}, "13800138000", "123456", 10, ""); err == nil ||
		err.Error() != "短信认证配置不完整：access_key/secret_key/dypns_sign_name/dypns_template_code" {
		t.Errorf("expected config error, got %v", err)
	}
	// Invalid verification code length/format.
	if _, err := SendDypns(context.Background(), config, "13800138000", "12ab", 10, "100001"); err == nil ||
		err.Error() != "短信验证码必须是 4~6 位数字" {
		t.Errorf("expected code validation error, got %v", err)
	}
}

func TestSendTencent(t *testing.T) {
	var gotBody map[string]any
	var gotHeaders http.Header
	var gotAuthValid bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		gotHeaders = r.Header.Clone()
		gotAuthValid = verifyTencentAuth(r, string(body), "test-sk")
		if gotBody["TemplateId"] == "10001" {
			_, _ = w.Write([]byte(`{"Response":{"SendStatusSet":[{"Code":"Ok","Message":"send success"}]}}`))
			return
		}
		if gotBody["TemplateId"] == "bad-status" {
			_, _ = w.Write([]byte(`{"Response":{"SendStatusSet":[{"Code":"LimitExceeded.PhoneNumberThirtySecondLimit","Message":"the number of sms messages exceeds the limit"}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"Response":{"Error":{"Code":"AuthFailure","Message":"签名错误"}}}`))
	}))
	defer server.Close()
	t.Setenv("TENCENT_SMS_ENDPOINT", server.URL)
	t.Setenv("SMS_DRIVER", "")

	config := map[string]any{
		"sdk_app_id": "1400000000", "secret_id": "AKIDtest", "secret_key": "test-sk", "sign_name": "测试签名",
	}
	if _, err := SendTencent(context.Background(), config, "13800138000", "10001", "654321"); err != nil {
		t.Fatalf("SendTencent: %v", err)
	}
	if gotHeaders.Get("X-TC-Action") != "SendSms" || gotHeaders.Get("X-TC-Version") != "2021-01-11" ||
		gotHeaders.Get("X-TC-Region") != "ap-guangzhou" {
		t.Errorf("tc headers = %v", gotHeaders)
	}
	if !strings.HasPrefix(gotHeaders.Get("Authorization"), "TC3-HMAC-SHA256 Credential=AKIDtest/") ||
		!strings.Contains(gotHeaders.Get("Authorization"), "SignedHeaders=content-type;host") {
		t.Errorf("authorization header = %q", gotHeaders.Get("Authorization"))
	}
	if !gotAuthValid {
		t.Errorf("TC3 signature did not verify: %q body=%s", gotHeaders.Get("Authorization"), MarshalJSON(gotBody))
	}
	if gotBody["SmsSdkAppId"] != "1400000000" || gotBody["SignName"] != "测试签名" || gotBody["TemplateId"] != "10001" {
		t.Errorf("payload = %v", gotBody)
	}
	if phones, _ := gotBody["PhoneNumberSet"].([]any); len(phones) != 1 || phones[0] != "+8613800138000" {
		t.Errorf("PhoneNumberSet = %v", gotBody["PhoneNumberSet"])
	}
	if params, _ := gotBody["TemplateParamSet"].([]any); len(params) != 1 || params[0] != "654321" {
		t.Errorf("TemplateParamSet = %v", gotBody["TemplateParamSet"])
	}

	// Response.Error surfaces its Message.
	if _, err := SendTencent(context.Background(), config, "13800138000", "err", "654321"); err == nil || err.Error() != "签名错误" {
		t.Errorf("expected error response message, got %v", err)
	}
	// SendStatusSet failure surfaces the first status Message.
	if _, err := SendTencent(context.Background(), config, "13800138000", "bad-status", "654321"); err == nil ||
		err.Error() != "the number of sms messages exceeds the limit" {
		t.Errorf("expected status failure message, got %v", err)
	}
	// Missing config keys.
	if _, err := SendTencent(context.Background(), map[string]any{"sdk_app_id": "1", "sign_name": "s"}, "13800138000", "10001", "123456"); err == nil ||
		err.Error() != "腾讯云短信配置不完整：sdk_app_id/secret_id/secret_key/sign_name" {
		t.Errorf("expected config error, got %v", err)
	}
}

// verifyTencentAuth recomputes the TC3-HMAC-SHA256 signature from the received
// request to ensure the canonical request and headers are well formed.
func verifyTencentAuth(r *http.Request, body, secretKey string) bool {
	timestamp := r.Header.Get("X-TC-Timestamp")
	authorization := r.Header.Get("Authorization")
	credential := "Credential=AKIDtest/"
	index := strings.Index(authorization, credential)
	if index < 0 {
		return false
	}
	rest := authorization[index+len(credential):]
	scopeEnd := strings.Index(rest, ",")
	if scopeEnd < 0 {
		return false
	}
	scope := rest[:scopeEnd]
	canonicalHeaders := "content-type:" + strings.ToLower(r.Header.Get("Content-Type")) + "\nhost:" + r.Host + "\n"
	canonicalRequest := strings.Join([]string{
		http.MethodPost, "/", "", canonicalHeaders, "content-type;host", sha256Hex(body),
	}, "\n")
	stringToSign := strings.Join([]string{
		"TC3-HMAC-SHA256", timestamp, scope, sha256Hex(canonicalRequest),
	}, "\n")
	date := strings.SplitN(scope, "/", 2)[0]
	secretDate := hmacSHA256([]byte("TC3"+secretKey), date)
	secretService := hmacSHA256(secretDate, "sms")
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := "Signature=" + hexString(hmacSHA256(secretSigning, stringToSign))
	return strings.HasSuffix(authorization, signature)
}

func hexString(value []byte) string {
	const alphabet = "0123456789abcdef"
	out := make([]byte, len(value)*2)
	for i, b := range value {
		out[i*2] = alphabet[b>>4]
		out[i*2+1] = alphabet[b&0x0f]
	}
	return string(out)
}

func TestFriendlySMSError(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"", "短信服务暂时不可用，请稍后重试"},
		{"isv.BUSINESS_LIMIT_CONTROL: frequency limit", "运营商号码认证频控：同一号码 60 秒内只能发送一次；若持续失败请到号码认证控制台查看频次设置或更换测试号码"},
		{"Rate Limit exceeded", "运营商号码认证频控：同一号码 60 秒内只能发送一次；若持续失败请到号码认证控制台查看频次设置或更换测试号码"},
		{"签名或者模版无效", "当前模板与短信路线不匹配，请改用号码认证模板或检查模板编码"},
		{"InvalidParameter", "当前模板与短信路线不匹配，请改用号码认证模板或检查模板编码"},
		{"余额不足", "余额不足"},
		{"unknown english error", "短信服务返回异常，请检查短信配置或稍后重试"},
	}
	for _, tc := range cases {
		if got := FriendlySMSError(tc.raw); got != tc.want {
			t.Errorf("FriendlySMSError(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestSMSLogDriverAndMasking(t *testing.T) {
	t.Setenv("SMS_DRIVER", "log")
	result, err := SendDysms(context.Background(), map[string]any{}, "13800138000", "SMS_X", map[string]any{"code": "1"})
	if err != nil || Stringify(result["Code"]) != "OK" {
		t.Errorf("log driver dysms = (%v, %v)", result, err)
	}
	if _, err := SendDypns(context.Background(), map[string]any{}, "13800138000", "123456", 5, ""); err != nil {
		t.Errorf("log driver dypns: %v", err)
	}
	if _, err := SendTencent(context.Background(), map[string]any{}, "13800138000", "10001", "123456"); err != nil {
		t.Errorf("log driver tencent: %v", err)
	}

	if got := MaskMobile("13800138000"); got != "138****8000" {
		t.Errorf("MaskMobile = %q", got)
	}
	if got := MaskMobile("12345"); got != "12345" {
		t.Errorf("MaskMobile(short) = %q", got)
	}
	if got := maskEmail("alice@example.com"); got != "al***@example.com" {
		t.Errorf("maskEmail = %q", got)
	}
	if got := maskEmail("a@example.com"); got != "a***@example.com" {
		t.Errorf("maskEmail(short) = %q", got)
	}
	hex := randomHex(12)
	if len(hex) != 12 || strings.Trim(hex, "0123456789abcdef") != "" {
		t.Errorf("randomHex = %q", hex)
	}
	if isDigits("123") == false || isDigits("12a") == true || isDigits("") == true {
		t.Error("isDigits mismatch")
	}
}
