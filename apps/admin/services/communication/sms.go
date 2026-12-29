package communication

import (
	"bytes"
	"context"
	"crypto/hmac"
	crand "crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	defaultDysmsEndpoint   = "https://dysmsapi.aliyuncs.com/"
	defaultDypnsEndpoint   = "https://dypnsapi.aliyuncs.com/"
	defaultTencentEndpoint = "https://sms.tencentcloudapi.com"
	aliyunSMSTencentVer    = "2017-05-25"
	tencentSMSVersion      = "2021-01-11"
	smsHTTPTimeout         = 20 * time.Second
)

// IsSMSLogDriver reports whether SMS_DRIVER=log requests the log-only stub.
func IsSMSLogDriver() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SMS_DRIVER")), "log")
}

func smsEndpoint(envName, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return value
	}
	return fallback
}

func newSMSHTTPClient() *http.Client {
	return &http.Client{Timeout: smsHTTPTimeout}
}

// --- Alibaba Cloud RPC signature (dysms + dypns share the same algorithm) ---

func aliyunPercentEncode(value string) string {
	encoded := url.QueryEscape(value)
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")
	encoded = strings.ReplaceAll(encoded, "%7E", "~")
	return encoded
}

func aliyunSign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, aliyunPercentEncode(key)+"="+aliyunPercentEncode(params[key]))
	}
	query := strings.Join(parts, "&")
	stringToSign := "POST&" + aliyunPercentEncode("/") + "&" + aliyunPercentEncode(query)
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return query + "&Signature=" + aliyunPercentEncode(signature)
}

func aliyunCommonParams(accessKey, action, version string) map[string]string {
	return map[string]string{
		"Action":           action,
		"Version":          version,
		"RegionId":         "cn-hangzhou",
		"AccessKeyId":      accessKey,
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureVersion": "1.0",
		"SignatureNonce":   randomHex(8),
	}
}

func aliyunPost(ctx context.Context, endpoint string, params map[string]string, secret string) (map[string]any, error) {
	body := aliyunSign(params, secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := newSMSHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return parseAliyunResponse(string(raw)), nil
}

func parseAliyunResponse(raw string) map[string]any {
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err == nil && decoded != nil {
		return decoded
	}
	// Aliyun may answer with XML on some errors; pull out <Code>/<Message>
	// elements so Failures still surface a readable operator message.
	var result map[string]any
	decoder := xml.NewDecoder(strings.NewReader(raw))
	current := ""
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			current = element.Name.Local
		case xml.CharData:
			text := strings.TrimSpace(string(element))
			if text != "" && (current == "Code" || current == "Message") {
				if result == nil {
					result = map[string]any{}
				}
				result[current] = text
			}
		case xml.EndElement:
			current = ""
		}
	}
	if result != nil {
		return result
	}
	return map[string]any{"Message": raw}
}

// --- Aliyun dysms ---

// SendDysms sends a regular Aliyun SMS through dysmsapi SendSms.
func SendDysms(ctx context.Context, config map[string]any, mobile, templateCode string, data map[string]any) (map[string]any, error) {
	if IsSMSLogDriver() {
		log.Printf("sms driver=log (dysms): to=%s template=%s data=%s", maskMobile(mobile), templateCode, MarshalJSON(data))
		return map[string]any{"Code": "OK", "Message": "log"}, nil
	}
	accessKey := ConfigText(config, "access_key", "app_id")
	secretKey := ConfigText(config, "secret_key", "app_key")
	signName := ConfigText(config, "sign_name")
	if accessKey == "" || secretKey == "" || signName == "" {
		return nil, errors.New("短信配置不完整：access_key/secret_key/sign_name")
	}
	params := aliyunCommonParams(accessKey, "SendSms", aliyunSMSTencentVer)
	params["PhoneNumbers"] = mobile
	params["SignName"] = signName
	params["TemplateCode"] = templateCode
	params["TemplateParam"] = MarshalJSON(data)
	endpoint := smsEndpoint("ALIYUN_SMS_ENDPOINT", defaultDysmsEndpoint)
	result, err := aliyunPost(ctx, endpoint, params, secretKey)
	if err != nil {
		return nil, fmt.Errorf("阿里云短信请求失败：%w", err)
	}
	if Stringify(result["Code"]) != "OK" {
		message := Stringify(result["Message"])
		if message == "" {
			message = "短信发送失败"
		}
		return result, errors.New(message)
	}
	return result, nil
}

// --- Aliyun dypns (personal-developer verification-code route) ---

// SendDypns sends a verification code SMS through dypnsapi SendSmsVerifyCode.
func SendDypns(ctx context.Context, config map[string]any, mobile, code string, validMinutes int, templateCode string) (map[string]any, error) {
	if IsSMSLogDriver() {
		log.Printf("sms driver=log (dypns): to=%s template=%s", maskMobile(mobile), templateCode)
		return map[string]any{"Code": "OK", "Message": "log"}, nil
	}
	accessKey := ConfigText(config, "access_key", "app_id")
	secretKey := ConfigText(config, "secret_key", "app_key")
	signName := ConfigText(config, "dypns_sign_name", "sign_name")
	if templateCode == "" {
		templateCode = ConfigText(config, "dypns_template_code", "template_code")
	}
	if accessKey == "" || secretKey == "" || signName == "" || templateCode == "" {
		return nil, errors.New("短信认证配置不完整：access_key/secret_key/dypns_sign_name/dypns_template_code")
	}
	if len(code) < 4 || len(code) > 6 || !isDigits(code) {
		return nil, errors.New("短信验证码必须是 4~6 位数字")
	}
	if validMinutes <= 0 {
		validMinutes = 10
	}
	params := aliyunCommonParams(accessKey, "SendSmsVerifyCode", aliyunSMSTencentVer)
	params["PhoneNumber"] = mobile
	params["CountryCode"] = "86"
	params["SignName"] = signName
	params["TemplateCode"] = templateCode
	params["TemplateParam"] = MarshalJSON(map[string]string{"code": code, "min": fmt.Sprintf("%d", validMinutes)})
	params["CodeType"] = "1"
	params["CodeLength"] = fmt.Sprintf("%d", len(code))
	params["ValidTime"] = fmt.Sprintf("%d", validMinutes*60)
	params["Interval"] = "60"
	params["DuplicatePolicy"] = "1"
	params["ReturnVerifyCode"] = "false"
	endpoint := smsEndpoint("ALIYUN_DYPNS_ENDPOINT", defaultDypnsEndpoint)
	result, err := aliyunPost(ctx, endpoint, params, secretKey)
	if err != nil {
		return nil, fmt.Errorf("短信认证请求失败：%w", err)
	}
	if Stringify(result["Code"]) != "OK" {
		message := Stringify(result["Message"])
		if message == "" {
			message = "短信发送失败"
		}
		return result, errors.New(message)
	}
	return result, nil
}

// --- Tencent Cloud SMS (TC3-HMAC-SHA256) ---

// SendTencent sends an SMS through Tencent Cloud SendSms.
func SendTencent(ctx context.Context, config map[string]any, mobile, templateID, code string) (map[string]any, error) {
	if IsSMSLogDriver() {
		log.Printf("sms driver=log (tencent): to=%s template=%s", maskMobile(mobile), templateID)
		return map[string]any{"Response": map[string]any{"SendStatusSet": []any{map[string]any{"Code": "Ok"}}}}, nil
	}
	sdkAppID := ConfigText(config, "sdk_app_id", "app_id")
	secretID := ConfigText(config, "secret_id", "access_key")
	secretKey := ConfigText(config, "secret_key", "app_key")
	signName := ConfigText(config, "sign_name")
	if sdkAppID == "" || secretID == "" || secretKey == "" || signName == "" {
		return nil, errors.New("腾讯云短信配置不完整：sdk_app_id/secret_id/secret_key/sign_name")
	}

	payload := map[string]any{
		"PhoneNumberSet":   []string{"+86" + mobile},
		"SmsSdkAppId":      sdkAppID,
		"SignName":         signName,
		"TemplateId":       templateID,
		"TemplateParamSet": []string{code},
	}
	payloadJSON := MarshalJSON(payload)
	endpoint := smsEndpoint("TENCENT_SMS_ENDPOINT", defaultTencentEndpoint)
	result, err := tencentPost(ctx, endpoint, payloadJSON, secretID, secretKey)
	if err != nil {
		return nil, fmt.Errorf("腾讯云短信请求失败：%w", err)
	}
	if message, ok := tencentSendFailure(result); ok {
		return result, errors.New(message)
	}
	return result, nil
}

func tencentSendFailure(result map[string]any) (string, bool) {
	response, _ := result["Response"].(map[string]any)
	if response == nil {
		return "", false
	}
	if errorInfo, ok := response["Error"].(map[string]any); ok && errorInfo != nil {
		message := Stringify(errorInfo["Message"])
		if message == "" {
			message = Stringify(errorInfo["Code"])
		}
		if message != "" {
			return message, true
		}
	}
	if statuses, ok := response["SendStatusSet"].([]any); ok && len(statuses) > 0 {
		if first, ok := statuses[0].(map[string]any); ok {
			code := Stringify(first["Code"])
			if code != "Ok" {
				message := Stringify(first["Message"])
				if message == "" {
					message = code
				}
				return message, true
			}
		}
	}
	return "", false
}

func tencentPost(ctx context.Context, endpoint, payload, secretID, secretKey string) (map[string]any, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	host := parsed.Host
	service := "sms"
	action := "SendSms"
	version := tencentSMSVersion
	contentType := "application/json; charset=utf-8"

	timestamp := time.Now().Unix()
	date := time.Unix(timestamp, 0).UTC().Format("2006-01-02")
	hashedPayload := sha256Hex(payload)
	canonicalHeaders := "content-type:" + strings.ToLower(contentType) + "\nhost:" + host + "\n"
	signedHeaders := "content-type;host"
	canonicalRequest := strings.Join([]string{
		http.MethodPost,
		"/",
		"",
		canonicalHeaders,
		signedHeaders,
		hashedPayload,
	}, "\n")
	credentialScope := date + "/" + service + "/tc3_request"
	hashedCanonicalRequest := sha256Hex(canonicalRequest)
	stringToSign := strings.Join([]string{
		"TC3-HMAC-SHA256",
		fmt.Sprintf("%d", timestamp),
		credentialScope,
		hashedCanonicalRequest,
	}, "\n")

	secretDate := hmacSHA256([]byte("TC3"+secretKey), date)
	secretService := hmacSHA256(secretDate, service)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))
	authorization := "TC3-HMAC-SHA256 Credential=" + secretID + "/" + credentialScope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Host", host)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Timestamp", fmt.Sprintf("%d", timestamp))
	req.Header.Set("X-TC-Version", version)
	req.Header.Set("X-TC-Region", "ap-guangzhou")
	req.Header.Set("Authorization", authorization)

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	client := &http.Client{Timeout: smsHTTPTimeout, Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("响应解析失败：%w", err)
	}
	return result, nil
}

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, text string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(text))
	return mac.Sum(nil)
}

// FriendlySMSError converts raw operator errors into the user-facing copy
// returned by the config test endpoint (exact port of ConfigTestService).
func FriendlySMSError(message string) string {
	errorText := strings.TrimSpace(message)
	if errorText == "" {
		return "短信服务暂时不可用，请稍后重试"
	}
	normalized := strings.ToLower(errorText)
	if strings.Contains(normalized, "frequency") || strings.Contains(normalized, "rate limit") {
		return "运营商号码认证频控：同一号码 60 秒内只能发送一次；若持续失败请到号码认证控制台查看频次设置或更换测试号码"
	}
	if strings.Contains(errorText, "签名或者模版无效") || strings.Contains(normalized, "invalid") {
		return "当前模板与短信路线不匹配，请改用号码认证模板或检查模板编码"
	}
	if hasChinese(errorText) {
		return errorText
	}
	return "短信服务返回异常，请检查短信配置或稍后重试"
}

func hasChinese(text string) bool {
	for _, char := range text {
		if char >= 0x4e00 && char <= 0x9fa5 {
			return true
		}
	}
	return false
}

func isDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, char := range text {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func randomHex(length int) string {
	const alphabet = "0123456789abcdef"
	result := make([]byte, length)
	random := make([]byte, length)
	if _, err := crand.Read(random); err != nil {
		for i := range random {
			random[i] = byte(time.Now().UnixNano() >> uint(i%8))
		}
	}
	for i, b := range random {
		result[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(result)
}

// maskEmail mirrors ConfigTestService::maskEmail (first two chars + ***@domain).
func maskEmail(email string) string {
	name, domain, _ := strings.Cut(email, "@")
	if len(name) > 2 {
		name = name[:2]
	}
	return name + "***@" + domain
}

// MaskMobile mirrors ConfigTestService::maskMobile (3 + **** + last 4).
func MaskMobile(mobile string) string {
	if len(mobile) < 7 {
		return mobile
	}
	return mobile[:3] + "****" + mobile[len(mobile)-4:]
}

func maskMobile(mobile string) string { return MaskMobile(mobile) }
