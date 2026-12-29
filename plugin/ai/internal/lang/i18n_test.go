package lang

import (
	"sort"
	"testing"
)

func TestBundlesHaveIdenticalKeys(t *testing.T) {
	for _, file := range []string{"messages.json", "errors.json"} {
		zh := locales["zh_CN"]
		en := locales["en"]
		var zhMap, enMap map[string]string
		if file == "messages.json" {
			zhMap, enMap = zh.Messages, en.Messages
		} else {
			zhMap, enMap = zh.Errors, en.Errors
		}
		if len(zhMap) == 0 || len(zhMap) != len(enMap) {
			t.Fatalf("%s length mismatch: zh=%d en=%d", file, len(zhMap), len(enMap))
		}
		zhKeys, enKeys := make([]string, 0, len(zhMap)), make([]string, 0, len(enMap))
		for k := range zhMap {
			zhKeys = append(zhKeys, k)
		}
		for k := range enMap {
			enKeys = append(enKeys, k)
		}
		sort.Strings(zhKeys)
		sort.Strings(enKeys)
		for i := range zhKeys {
			if zhKeys[i] != enKeys[i] {
				t.Fatalf("%s key mismatch: %s vs %s", file, zhKeys[i], enKeys[i])
			}
		}
	}
}

func TestMessageLocalizationAndParams(t *testing.T) {
	zh := Message("zh_CN", "ai.base.secret_missing", "", nil)
	en := Message("en", "ai.base.secret_missing", "", nil)
	if zh == "" || en == "" || zh == en {
		t.Fatalf("messages not localized: zh=%q en=%q", zh, en)
	}
	msg := Message("en", "ai.file.size_limit", "", map[string]string{"max": "20"})
	if msg == "" || msg == zh {
		t.Fatalf("unexpected parameterized message: %q", msg)
	}
	if got := LocalizeMessage("en", "接入点不存在"); got == "接入点不存在" || got == "" {
		t.Fatalf("Chinese literal not translated: %q", got)
	}
}
