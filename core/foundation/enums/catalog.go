// Package enums mirrors the PHP reference EnumService catalog. It is generated
// from .ref/madong-admin/app/enum/**/*.php by .qoder/gen_enums.php so that
// /system/dict/options/by-type resolves the same dict_type keys, option values,
// labels and colors as the original system.
package enums

import (
	"encoding/json"
	"sort"
)

// Option is one enum case (label/value/color/ext), matching EnumService.
type Option struct {
	Label string          `json:"label"`
	Value any             `json:"value"`
	Color string          `json:"color"`
	Ext   json.RawMessage `json:"ext"`
}

// Definition describes one enum class.
type Definition struct {
	Name          string   `json:"name"`
	Namespace     string   `json:"namespace"`
	Category      string   `json:"category"`
	CategoryLabel string   `json:"category_label"`
	Code          string   `json:"code"`
	Options       []Option `json:"options"`
	Count         int      `json:"count"`
}

var catalog = map[string]Definition{
	"common.CategoryEnum": {
		Name: "CategoryEnum", Namespace: "app\\enum\\common", Category: "common", CategoryLabel: "通用枚举", Code: "common.CategoryEnum",
		Options: []Option{
			{Label: "通用枚举", Value: "common", Color: "blue", Ext: json.RawMessage("[]")},
			{Label: "系统枚举", Value: "system", Color: "green", Ext: json.RawMessage("[]")},
			{Label: "开发枚举", Value: "dev", Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "监控枚举", Value: "monitor", Color: "red", Ext: json.RawMessage("[]")},
			{Label: "业务枚举", Value: "business", Color: "purple", Ext: json.RawMessage("[]")},
		},
	},
	"common.EnabledStatus": {
		Name: "EnabledStatus", Namespace: "app\\enum\\common", Category: "common", CategoryLabel: "通用枚举", Code: "common.EnabledStatus",
		Options: []Option{
			{Label: "启用", Value: 1, Color: "#4CAF50", Ext: json.RawMessage("[]")},
			{Label: "禁用", Value: 0, Color: "#FF5252", Ext: json.RawMessage("[]")},
		},
	},
	"common.FormType": {
		Name: "FormType", Namespace: "app\\enum\\common", Category: "common", CategoryLabel: "通用枚举", Code: "common.FormType",
		Options: []Option{
			{Label: "单行文本", Value: "Input", Color: "#409EFF", Ext: json.RawMessage("[]")},
			{Label: "数字", Value: "InputNumber", Color: "#67C23A", Ext: json.RawMessage("[]")},
			{Label: "下拉选择", Value: "Select", Color: "#E6A23C", Ext: json.RawMessage("[]")},
			{Label: "单选框", Value: "RadioGroup", Color: "#909399", Ext: json.RawMessage("[]")},
			{Label: "多选框", Value: "CheckboxGroup", Color: "#F56C6C", Ext: json.RawMessage("[]")},
			{Label: "远程下拉", Value: "ApiSelect", Color: "#C06C84", Ext: json.RawMessage("[]")},
			{Label: "远程单选", Value: "ApiRadioGroup", Color: "#6F42C1", Ext: json.RawMessage("[]")},
			{Label: "远程树选择", Value: "ApiTreeSelect", Color: "#3A8EE6", Ext: json.RawMessage("[]")},
			{Label: "远程级联", Value: "ApiCascader", Color: "#409EFF", Ext: json.RawMessage("[]")},
			{Label: "字典组件", Value: "ApiDict", Color: "#13CE66", Ext: json.RawMessage("[]")},
			{Label: "日期选择", Value: "DatePicker", Color: "#FF8C42", Ext: json.RawMessage("[]")},
			{Label: "文件上传", Value: "Upload", Color: "#FF4D4F", Ext: json.RawMessage("[]")},
			{Label: "富文本编辑器", Value: "Editor", Color: "#722ED1", Ext: json.RawMessage("[]")},
			{Label: "图标选择器", Value: "IconPicker", Color: "#FAAD14", Ext: json.RawMessage("[]")},
		},
	},
	"common.LangEnum": {
		Name: "LangEnum", Namespace: "app\\enum\\common", Category: "common", CategoryLabel: "通用枚举", Code: "common.LangEnum",
		Options: []Option{
			{Label: "ZhCN", Value: "zh_CN", Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "En", Value: "en", Color: "#1890ff", Ext: json.RawMessage("[]")},
		},
	},
	"common.PluginInstallEvent": {
		Name: "PluginInstallEvent", Namespace: "app\\enum\\common", Category: "common", CategoryLabel: "通用枚举", Code: "common.PluginInstallEvent",
		Options: []Option{
			{Label: "插件安装开始", Value: "plugin-install-start", Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "安装检查", Value: "plugin-install-check", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "备份前端目录", Value: "plugin-backup-frontend", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "执行安装SQL", Value: "plugin-execute-sql", Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "安装菜单", Value: "plugin-install-menu", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "合并插件依赖", Value: "plugin-merge-depend", Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "执行插件安装方法", Value: "plugin-execute-install-method", Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "安装迁移文件", Value: "plugin-install-migration-file", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "插件安装完成", Value: "plugin-install-completed", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "插件安装失败", Value: "plugin-install-failed", Color: "#722ed1", Ext: json.RawMessage("[]")},
			{Label: "插件卸载开始", Value: "plugin-uninstall-start", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "卸载检查", Value: "plugin-uninstall-check", Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "执行卸载SQL", Value: "plugin-execute-uninstall-sql", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "卸载菜单", Value: "plugin-uninstall-menu", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "执行插件卸载方法", Value: "plugin-execute-uninstall-method", Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "插件卸载完成", Value: "plugin-uninstall-completed", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "插件卸载失败", Value: "plugin-uninstall-failed", Color: "#722ed1", Ext: json.RawMessage("[]")},
		},
	},
	"common.YesNoStatus": {
		Name: "YesNoStatus", Namespace: "app\\enum\\common", Category: "common", CategoryLabel: "通用枚举", Code: "common.YesNoStatus",
		Options: []Option{
			{Label: "是", Value: 1, Color: "#4CAF50", Ext: json.RawMessage("[]")},
			{Label: "否", Value: 0, Color: "#FF5252", Ext: json.RawMessage("[]")},
		},
	},
	"content.MessageTemplatePushRule": {
		Name: "MessageTemplatePushRule", Namespace: "app\\enum\\content", Category: "content", CategoryLabel: "内容枚举", Code: "content.MessageTemplatePushRule",
		Options: []Option{
			{Label: "即时", Value: 0, Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "延迟", Value: 1, Color: "#fa541c", Ext: json.RawMessage("[]")},
		},
	},
	"content.MessageTemplateType": {
		Name: "MessageTemplateType", Namespace: "app\\enum\\content", Category: "content", CategoryLabel: "内容枚举", Code: "content.MessageTemplateType",
		Options: []Option{
			{Label: "站内消息", Value: "system", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "短信", Value: "sms", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "邮件", Value: "email", Color: "#722ed1", Ext: json.RawMessage("[]")},
			{Label: "Webhook", Value: "webhook", Color: "#722ed1", Ext: json.RawMessage("[]")},
		},
	},
	"member.BillCategory": {
		Name: "BillCategory", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.BillCategory",
		Options: []Option{
			{Label: "充值", Value: 1, Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "提现", Value: 2, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "订单", Value: 3, Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "退款", Value: 4, Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "积分", Value: 5, Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "签到", Value: 6, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "其他", Value: 99, Color: "#1890ff", Ext: json.RawMessage("[]")},
		},
	},
	"member.BillStatus": {
		Name: "BillStatus", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.BillStatus",
		Options: []Option{
			{Label: "待处理", Value: 0, Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "成功", Value: 1, Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "失败", Value: 2, Color: "#52c41a", Ext: json.RawMessage("[]")},
		},
	},
	"member.BillType": {
		Name: "BillType", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.BillType",
		Options: []Option{
			{Label: "收入", Value: 1, Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "支出", Value: 2, Color: "#722ed1", Ext: json.RawMessage("[]")},
		},
	},
	"member.MenuTarget": {
		Name: "MenuTarget", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.MenuTarget",
		Options: []Option{
			{Label: "当前窗口", Value: 1, Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "新窗口", Value: 2, Color: "#fa541c", Ext: json.RawMessage("[]")},
		},
	},
	"member.MenuType": {
		Name: "MenuType", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.MenuType",
		Options: []Option{
			{Label: "普通菜单", Value: 1, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "开通菜单", Value: 2, Color: "#1890ff", Ext: json.RawMessage("[]")},
		},
	},
	"member.PointSource": {
		Name: "PointSource", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.PointSource",
		Options: []Option{
			{Label: "签到", Value: "sign_in", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "购物", Value: "shopping", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "兑换", Value: "exchange", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "邀请", Value: "invite", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "注册", Value: "register", Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "活动", Value: "activity", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "过期", Value: "expired", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "处罚", Value: "penalty", Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "后台调整", Value: "admin", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "其他", Value: "other", Color: "#1890ff", Ext: json.RawMessage("[]")},
		},
	},
	"member.PointType": {
		Name: "PointType", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.PointType",
		Options: []Option{
			{Label: "增加", Value: 1, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "减少", Value: 2, Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "调整", Value: 3, Color: "#f5222d", Ext: json.RawMessage("[]")},
		},
	},
	"member.ThirdPartyPlatform": {
		Name: "ThirdPartyPlatform", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.ThirdPartyPlatform",
		Options: []Option{
			{Label: "QQ", Value: 1, Color: "#12b7f5", Ext: json.RawMessage("[]")},
			{Label: "微信", Value: 2, Color: "#07c160", Ext: json.RawMessage("[]")},
			{Label: "微博", Value: 3, Color: "#e6162d", Ext: json.RawMessage("[]")},
			{Label: "抖音", Value: 4, Color: "#161823", Ext: json.RawMessage("[]")},
			{Label: "微信公众号", Value: 5, Color: "#07c160", Ext: json.RawMessage("[]")},
			{Label: "微信小程序", Value: 6, Color: "#07c160", Ext: json.RawMessage("[]")},
			{Label: "Gitee", Value: 7, Color: "#c71d23", Ext: json.RawMessage("[]")},
			{Label: "GitHub", Value: 8, Color: "#24292f", Ext: json.RawMessage("[]")},
		},
	},
	"member.ThirdPartyStatus": {
		Name: "ThirdPartyStatus", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.ThirdPartyStatus",
		Options: []Option{
			{Label: "禁用", Value: 0, Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "启用", Value: 1, Color: "#13c2c2", Ext: json.RawMessage("[]")},
		},
	},
	"member.WithdrawAccountType": {
		Name: "WithdrawAccountType", Namespace: "app\\enum\\member", Category: "member", CategoryLabel: "会员枚举", Code: "member.WithdrawAccountType",
		Options: []Option{
			{Label: "银行卡", Value: 1, Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "支付宝", Value: 2, Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "微信", Value: 3, Color: "#eb2f96", Ext: json.RawMessage("[]")},
		},
	},
	"plugin.FrontendType": {
		Name: "FrontendType", Namespace: "app\\enum\\plugin", Category: "plugin", CategoryLabel: "插件枚举", Code: "plugin.FrontendType",
		Options: []Option{
			{Label: "WEB", Value: "web", Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "ADMIN", Value: "admin", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "MOBILE", Value: "mobile", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "H5", Value: "h5", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "DESKTOP", Value: "desktop", Color: "#13c2c2", Ext: json.RawMessage("[]")},
		},
	},
	"review.ReviewStatus": {
		Name: "ReviewStatus", Namespace: "app\\enum\\review", Category: "review", CategoryLabel: "审核枚举", Code: "review.ReviewStatus",
		Options: []Option{
			{Label: "待审核", Value: 0, Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "已通过", Value: 1, Color: "green", Ext: json.RawMessage("[]")},
			{Label: "已拒绝", Value: 2, Color: "red", Ext: json.RawMessage("[]")},
			{Label: "已取消", Value: 3, Color: "gray", Ext: json.RawMessage("[]")},
			{Label: "审批中", Value: 4, Color: "blue", Ext: json.RawMessage("[]")},
		},
	},
	"system.AdminType": {
		Name: "AdminType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.AdminType",
		Options: []Option{
			{Label: "全局超管", Value: "root", Color: "red", Ext: json.RawMessage("[]")},
			{Label: "平台管理员", Value: "platform", Color: "purple", Ext: json.RawMessage("[]")},
		},
	},
	"system.BusinessPlatform": {
		Name: "BusinessPlatform", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.BusinessPlatform",
		Options: []Option{
			{Label: "管理后台", Value: "admin", Color: "blue", Ext: json.RawMessage("[]")},
			{Label: "Web网站", Value: "web", Color: "pink", Ext: json.RawMessage("[]")},
			{Label: "API服务", Value: "api", Color: "cyan", Ext: json.RawMessage("[]")},
			{Label: "移动端", Value: "mobile", Color: "purple", Ext: json.RawMessage("[]")},
		},
	},
	"system.CloudStorage": {
		Name: "CloudStorage", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.CloudStorage",
		Options: []Option{
			{Label: "私有云(本地)", Value: "local", Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "阿里云", Value: "oss", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "腾讯云", Value: "cos", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "七牛云", Value: "qiniu", Color: "#722ed1", Ext: json.RawMessage("[]")},
			{Label: "亚马逊(S3)", Value: "s3", Color: "#13c2c2", Ext: json.RawMessage("[]")},
		},
	},
	"system.ConfigGroupCode": {
		Name: "ConfigGroupCode", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.ConfigGroupCode",
		Options: []Option{
			{Label: "默认配置", Value: "default", Color: "", Ext: json.RawMessage("[]")},
			{Label: "公共配置", Value: "public", Color: "success", Ext: json.RawMessage("[]")},
			{Label: "自定义配置", Value: "custom", Color: "warning", Ext: json.RawMessage("[]")},
		},
	},
	"system.DataPermission": {
		Name: "DataPermission", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.DataPermission",
		Options: []Option{
			{Label: "全部数据权限", Value: 1, Color: "green", Ext: json.RawMessage("[]")},
			{Label: "自定义数据权限", Value: 2, Color: "default", Ext: json.RawMessage("[]")},
			{Label: "本部门数据权限", Value: 3, Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "本部门及以下数据权限", Value: 4, Color: "cyan", Ext: json.RawMessage("[]")},
			{Label: "本人数据权限", Value: 5, Color: "error", Ext: json.RawMessage("[]")},
			{Label: "部门及以下或本人数据权限", Value: 6, Color: "default", Ext: json.RawMessage("[]")},
		},
	},
	"system.DbType": {
		Name: "DbType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.DbType",
		Options: []Option{
			{Label: "mysql", Value: "mysql", Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "pgsql", Value: "pgsql", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "sqlite", Value: "sqlite", Color: "#722ed1", Ext: json.RawMessage("[]")},
			{Label: "sqlsrv", Value: "sqlsrv", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "oci", Value: "oci", Color: "#13c2c2", Ext: json.RawMessage("[]")},
		},
	},
	"system.DictDataType": {
		Name: "DictDataType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.DictDataType",
		Options: []Option{
			{Label: "字符串", Value: 1, Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "整型", Value: 2, Color: "#52c41a", Ext: json.RawMessage("[]")},
		},
	},
	"system.LockedStatus": {
		Name: "LockedStatus", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.LockedStatus",
		Options: []Option{
			{Label: "是", Value: 1, Color: "#FF5252", Ext: json.RawMessage("[]")},
			{Label: "否", Value: 0, Color: "#4CAF50", Ext: json.RawMessage("[]")},
		},
	},
	"system.MenuOpenType": {
		Name: "MenuOpenType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MenuOpenType",
		Options: []Option{
			{Label: "无", Value: 0, Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "组件", Value: 1, Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "内链", Value: 2, Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "外链", Value: 3, Color: "#722ed1", Ext: json.RawMessage("[]")},
		},
	},
	"system.MenuSource": {
		Name: "MenuSource", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MenuSource",
		Options: []Option{
			{Label: "系统菜单", Value: "system", Color: "blue", Ext: json.RawMessage("[]")},
			{Label: "自动生成", Value: "auto_generate", Color: "green", Ext: json.RawMessage("[]")},
		},
	},
	"system.MenuType": {
		Name: "MenuType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MenuType",
		Options: []Option{
			{Label: "目录", Value: 1, Color: "#409EFF", Ext: json.RawMessage("[]")},
			{Label: "菜单", Value: 2, Color: "#67C23A", Ext: json.RawMessage("[]")},
			{Label: "按钮", Value: 3, Color: "#E6A23C", Ext: json.RawMessage("[]")},
			{Label: "接口", Value: 4, Color: "#909399", Ext: json.RawMessage("[]")},
		},
	},
	"system.MessageEvent": {
		Name: "MessageEvent", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MessageEvent",
		Options: []Option{
			{Label: "默认", Value: "message", Color: "#fa541c", Ext: json.RawMessage("[]")},
		},
	},
	"system.MessagePriority": {
		Name: "MessagePriority", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MessagePriority",
		Options: []Option{
			{Label: "低", Value: 1, Color: "info", Ext: json.RawMessage("[]")},
			{Label: "普通", Value: 3, Color: "default", Ext: json.RawMessage("[]")},
			{Label: "高", Value: 5, Color: "warning", Ext: json.RawMessage("[]")},
			{Label: "紧急", Value: 8, Color: "danger", Ext: json.RawMessage("[]")},
			{Label: "关键", Value: 10, Color: "danger", Ext: json.RawMessage("[]")},
		},
	},
	"system.MessageStatus": {
		Name: "MessageStatus", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MessageStatus",
		Options: []Option{
			{Label: "未读", Value: "unread", Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "已读", Value: "read", Color: "green", Ext: json.RawMessage("[]")},
		},
	},
	"system.MessageType": {
		Name: "MessageType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.MessageType",
		Options: []Option{
			{Label: "系统", Value: 1, Color: "blue", Ext: json.RawMessage("[]")},
			{Label: "公告", Value: 2, Color: "green", Ext: json.RawMessage("[]")},
			{Label: "操作日志", Value: 3, Color: "grey", Ext: json.RawMessage("[]")},
			{Label: "警告", Value: 4, Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "私信", Value: 5, Color: "purple", Ext: json.RawMessage("[]")},
			{Label: "工作流", Value: 6, Color: "cyan", Ext: json.RawMessage("[]")},
		},
	},
	"system.NoticeType": {
		Name: "NoticeType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.NoticeType",
		Options: []Option{
			{Label: "公告", Value: "announcement", Color: "#2196F3", Ext: json.RawMessage("[]")},
			{Label: "通知", Value: "notice", Color: "#4CAF50", Ext: json.RawMessage("[]")},
		},
	},
	"system.OperationResult": {
		Name: "OperationResult", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.OperationResult",
		Options: []Option{
			{Label: "成功", Value: 0, Color: "success", Ext: json.RawMessage("[]")},
			{Label: "失败", Value: -1, Color: "error", Ext: json.RawMessage("[]")},
		},
	},
	"system.PolicyPrefix": {
		Name: "PolicyPrefix", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.PolicyPrefix",
		Options: []Option{
			{Label: "角色权限", Value: "role:", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "开发相关权限", Value: "dev:", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "用户直接权限", Value: "user:", Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "菜单资源标识", Value: "menu:", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "路由资源标识", Value: "route:", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "按钮资源标识", Value: "button:", Color: "#f5222d", Ext: json.RawMessage("[]")},
		},
	},
	"system.RequestMethod": {
		Name: "RequestMethod", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.RequestMethod",
		Options: []Option{
			{Label: "GET", Value: "GET", Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "POST", Value: "POST", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "PUT", Value: "PUT", Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "DELETE", Value: "DELETE", Color: "#52c41a", Ext: json.RawMessage("[]")},
		},
	},
	"system.RoleType": {
		Name: "RoleType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.RoleType",
		Options: []Option{
			{Label: "普通角色", Value: 1, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "数据角色", Value: 2, Color: "#eb2f96", Ext: json.RawMessage("[]")},
		},
	},
	"system.Sex": {
		Name: "Sex", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.Sex",
		Options: []Option{
			{Label: "男", Value: 1, Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "女", Value: 2, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "未知", Value: 0, Color: "#fa541c", Ext: json.RawMessage("[]")},
		},
	},
	"system.TaskScheduleCycle": {
		Name: "TaskScheduleCycle", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.TaskScheduleCycle",
		Options: []Option{
			{Label: "每天", Value: 1, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "每小时", Value: 2, Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "每周", Value: 3, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "每月", Value: 4, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "每年", Value: 5, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "N小时", Value: 6, Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "N分钟", Value: 7, Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "N秒", Value: 8, Color: "#f5222d", Ext: json.RawMessage("[]")},
		},
	},
	"system.TaskScheduleMode": {
		Name: "TaskScheduleMode", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.TaskScheduleMode",
		Options: []Option{
			{Label: "循环", Value: 1, Color: "#2196F3", Ext: json.RawMessage("[]")},
			{Label: "单次", Value: 0, Color: "#4CAF50", Ext: json.RawMessage("[]")},
		},
	},
	"system.TaskScheduleType": {
		Name: "TaskScheduleType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.TaskScheduleType",
		Options: []Option{
			{Label: "HTTP 请求（GET/POST）", Value: 1, Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "PHP 代码执行", Value: 2, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "系统命令执行", Value: 3, Color: "#722ed1", Ext: json.RawMessage("[]")},
			{Label: "任务调度", Value: 4, Color: "#52c41a", Ext: json.RawMessage("[]")},
		},
	},
	"system.UserAdminType": {
		Name: "UserAdminType", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.UserAdminType",
		Options: []Option{
			{Label: "超级管理员", Value: 1, Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "普通管理员", Value: 2, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "CODE", Value: "CODE", Color: "#722ed1", Ext: json.RawMessage("[]")},
		},
	},
	"system.Week": {
		Name: "Week", Namespace: "app\\enum\\system", Category: "system", CategoryLabel: "系统枚举", Code: "system.Week",
		Options: []Option{
			{Label: "周一", Value: 1, Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "周二", Value: 2, Color: "#fa541c", Ext: json.RawMessage("[]")},
			{Label: "周三", Value: 3, Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "周四", Value: 4, Color: "#faad14", Ext: json.RawMessage("[]")},
			{Label: "周五", Value: 5, Color: "#13c2c2", Ext: json.RawMessage("[]")},
			{Label: "周六", Value: 6, Color: "#1890ff", Ext: json.RawMessage("[]")},
			{Label: "周日", Value: 0, Color: "#eb2f96", Ext: json.RawMessage("[]")},
		},
	},
	"terminal.CommandEvent": {
		Name: "CommandEvent", Namespace: "app\\enum\\terminal", Category: "terminal", CategoryLabel: "终端枚举", Code: "terminal.CommandEvent",
		Options: []Option{
			{Label: "链接成功", Value: "command-link", Color: "#52c41a", Ext: json.RawMessage("[]")},
			{Label: "执行成功", Value: "command-success", Color: "#722ed1", Ext: json.RawMessage("[]")},
			{Label: "执行完成", Value: "command-completed", Color: "#f5222d", Ext: json.RawMessage("[]")},
			{Label: "执行出错", Value: "command-error", Color: "#eb2f96", Ext: json.RawMessage("[]")},
			{Label: "默认", Value: "message", Color: "#fa541c", Ext: json.RawMessage("[]")},
		},
	},
	"terminal.CommandTaskStatus": {
		Name: "CommandTaskStatus", Namespace: "app\\enum\\terminal", Category: "terminal", CategoryLabel: "终端枚举", Code: "terminal.CommandTaskStatus",
		Options: []Option{
			{Label: "任务已创建，等待执行", Value: 0, Color: "purple", Ext: json.RawMessage("[]")},
			{Label: "任务正在建立连接", Value: 1, Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "任务正在执行中", Value: 2, Color: "orange", Ext: json.RawMessage("[]")},
			{Label: "任务执行成功", Value: 3, Color: "green", Ext: json.RawMessage("[]")},
			{Label: "任务执行失败", Value: 4, Color: "red", Ext: json.RawMessage("[]")},
			{Label: "任务状态未知", Value: 5, Color: "blue", Ext: json.RawMessage("[]")},
		},
	},
	"web.MenuCategory": {
		Name: "MenuCategory", Namespace: "app\\enum\\web", Category: "web", CategoryLabel: "网站枚举", Code: "web.MenuCategory",
		Options: []Option{
			{Label: "导航菜单", Value: 1, Color: "#409EFF", Ext: json.RawMessage("[]")},
			{Label: "会员菜单", Value: 2, Color: "#67C23A", Ext: json.RawMessage("[]")},
			{Label: "头部动作菜单", Value: 3, Color: "#E6A23C", Ext: json.RawMessage("[]")},
			{Label: "底部菜单", Value: 4, Color: "#909399", Ext: json.RawMessage("[]")},
		},
	},
	"web.MenuTarget": {
		Name: "MenuTarget", Namespace: "app\\enum\\web", Category: "web", CategoryLabel: "网站枚举", Code: "web.MenuTarget",
		Options: []Option{
			{Label: "当前窗口", Value: 1, Color: "#409EFF", Ext: json.RawMessage("[]")},
			{Label: "新窗口", Value: 2, Color: "#E6A23C", Ext: json.RawMessage("[]")},
		},
	},
	"web.MenuType": {
		Name: "MenuType", Namespace: "app\\enum\\web", Category: "web", CategoryLabel: "网站枚举", Code: "web.MenuType",
		Options: []Option{
			{Label: "目录", Value: 1, Color: "#409EFF", Ext: json.RawMessage("[]")},
			{Label: "导航菜单", Value: 2, Color: "#67C23A", Ext: json.RawMessage("[]")},
			{Label: "外部链接", Value: 3, Color: "#E6A23C", Ext: json.RawMessage("[]")},
			{Label: "单页面", Value: 4, Color: "#909399", Ext: json.RawMessage("[]")},
		},
	},
}

// Lookup returns the enum options for a case-insensitive enum code. An empty
// slice means the code is not a known enum (the caller then falls back to the
// sys_dict_item registry).
func Lookup(code string) []Option {
	if def, ok := catalog[code]; ok {
		return def.Options
	}
	for key, def := range catalog {
		if stringsEqualFold(key, code) {
			return def.Options
		}
	}
	return nil
}

// All returns all enum definitions ordered by code, matching EnumService::getAllEnums.
func All() []Definition {
	codes := make([]string, 0, len(catalog))
	for code := range catalog {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	out := make([]Definition, 0, len(codes))
	for _, code := range codes {
		def := catalog[code]
		def.Count = len(def.Options)
		out = append(out, def)
	}
	return out
}

func stringsEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
