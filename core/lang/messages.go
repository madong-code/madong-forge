package lang

import (
	"strings"

	framework "madong/lang"
)

// messageKeys maps literal Chinese envelope messages emitted by handlers to
// framework translation keys. Only exact known literals are localized so
// dynamic validation details and domain-specific error context stay intact.
var messageKeys = map[string]string{
	"操作成功":    "common.operation.success",
	"操作失败":    "common.operation.fail",
	"保存成功":    "common.operation.save.success",
	"保存失败":    "common.operation.save.fail",
	"删除成功":    "common.operation.delete.success",
	"删除失败":    "common.operation.delete.fail",
	"更新成功":    "common.operation.update.success",
	"更新失败":    "common.operation.update.fail",
	"提交成功":    "common.operation.submit.success",
	"提交失败":    "common.operation.submit.fail",
	"上传成功":    "common.operation.upload.success",
	"上传失败":    "common.operation.upload.fail",
	"下载成功":    "common.operation.download.success",
	"下载失败":    "common.operation.download.fail",
	"获取成功":    "common.status.completed",
	"执行完成":    "common.status.completed",
	"数据未找到":   "common.status.no_data",
	"参数错误":    "common.http.400",
	"参数异常":    "common.http.400",
	"权限不足":    "common.status.permission_denied",
	"登录已过期":   "common.status.login_expired",
	"未授权":     "common.http.401",
	"禁止访问":    "common.http.403",
	"服务器内部错误": "common.http.500",
}

// LocalizeMessage translates a known literal message into the requested locale.
// The default locale is returned verbatim so the shared madong frontend and the
// golden response baseline keep their exact wording.
func LocalizeMessage(locale, msg string) string {
	if msg == "" || locale == "" || locale == DefaultLocale() {
		return msg
	}
	if key, ok := messageKeys[msg]; ok {
		if text, ok := AppTranslate(locale, key, nil); ok {
			return text
		}
	}
	if text, ok := lookupEnvelopeMessage(locale, msg); ok {
		return text
	}
	return msg
}

// lookupEnvelopeMessage resolves handler response literals from lang/<locale>/envelope.json.
// Exact matches are preferred; messages with dynamic detail after a colon keep
// the suffix by matching the translated prefix (or its format-string template).
func lookupEnvelopeMessage(locale, msg string) (string, bool) {
	bundle, err := framework.Bundle(locale, "envelope")
	if err != nil {
		return "", false
	}
	if text, ok := bundle[msg].(string); ok {
		return text, true
	}
	for _, sep := range []string{": ", "：", ":"} {
		idx := strings.Index(msg, sep)
		if idx < 0 {
			continue
		}
		prefix := msg[:idx+len(sep)]
		detail := msg[idx+len(sep):]
		if text, ok := bundle[prefix].(string); ok {
			return text + detail, true
		}
		for _, placeholder := range []string{"%s", "%w", "%d"} {
			if templ, ok := bundle[prefix+placeholder].(string); ok {
				return strings.Replace(templ, placeholder, detail, 1), true
			}
		}
	}
	return "", false
}
