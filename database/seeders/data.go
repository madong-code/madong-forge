package seeders

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// seedData 内嵌种子数据:原版 resource/data/*.php 经 scripts/convert_seed_data.php
// 转出的 JSON(校验脚本 scripts/validate_seed_data.php)。
//
//go:embed data
var seedData embed.FS

// decodeSeed 读取并解码一份种子数据文件到 dst。
func decodeSeed(name string, dst any) error {
	raw, err := seedData.ReadFile("data/" + name)
	if err != nil {
		return fmt.Errorf("read seed data %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode seed data %s: %w", name, err)
	}

	return nil
}

// str 取指针字符串,PHP `?? 默认值` 语义(null/缺省回落)。
func str(v *string, fallback string) string {
	if v != nil {
		return *v
	}

	return fallback
}

// num 取指针整数,PHP `?? 默认值` 语义(null/缺省回落)。
func num(v *int64, fallback int64) int64 {
	if v != nil {
		return *v
	}

	return fallback
}

// isNullRaw 判断 RawMessage 是否为缺省或 JSON null。
func isNullRaw(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)

	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}

// scalarString 把 JSON 标量转成 PHP 写库时的字符串形态
// (int 1 → "1"、字符串去引号、null/缺省 → 空串)。
func scalarString(raw json.RawMessage) string {
	if isNullRaw(raw) {
		return ""
	}
	trimmed := bytes.TrimSpace(raw)
	var scalar any
	if err := json.Unmarshal(trimmed, &scalar); err != nil {
		return string(trimmed)
	}
	switch value := scalar.(type) {
	case string:
		return value
	case bool:
		if value {
			return "1"
		}

		return "0"
	case float64:
		if value == math.Trunc(value) {
			return strconv.FormatInt(int64(value), 10)
		}

		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return string(trimmed)
	}
}

// compactJSON 把数组/对象 RawMessage 压成单行 JSON(等价 PHP
// json_encode + JSON_UNESCAPED_UNICODE,保持键序),标量与 null 返回空串之外的形态。
func compactJSON(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return string(trimmed)
	}

	return buf.String()
}
