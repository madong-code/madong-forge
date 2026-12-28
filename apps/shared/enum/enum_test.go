package enum_test

import (
	"encoding/json"
	"fmt"
	"madong/apps/shared/enum"
	common "madong/apps/shared/enum/common"
	review "madong/apps/shared/enum/review"
	system "madong/apps/shared/enum/system"
	"os"
	"testing"
)

func TestRegistryMatchesGoldenDictEnumKeys(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/fixtures/golden/dict_enum_options.json")
	if err != nil {
		t.Fatalf("read golden dict enum options: %v", err)
	}
	var golden map[string]struct {
		Options []enum.Option `json:"options"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("decode golden: %v", err)
	}
	if len(golden) < 30 {
		t.Fatalf("golden has too few dict enum keys: %d", len(golden))
	}
	for key, want := range golden {
		got := enum.Lookup(key)
		if len(got) == 0 && len(want.Options) > 0 {
			// system.DictGroupCode is served from the sys_dict_item registry fallback.
			if key == "system.DictGroupCode" {
				continue
			}
			t.Errorf("Lookup(%q) returned no enum options", key)
			continue
		}
		if len(got) != len(want.Options) {
			t.Errorf("Lookup(%q) count = %d, want %d", key, len(got), len(want.Options))
			continue
		}
		for i := range got {
			if got[i].Label != want.Options[i].Label ||
				fmt.Sprint(got[i].Value) != fmt.Sprint(want.Options[i].Value) ||
				got[i].Color != want.Options[i].Color {
				t.Errorf("Lookup(%q)[%d] = %+v, want %+v", key, i, got[i], want.Options[i])
			}
		}
	}
}

func TestTypedEnums(t *testing.T) {
	if common.EnabledStatusENABLED.Code() != 1 || common.EnabledStatusENABLED.Label() != "启用" ||
		common.EnabledStatusENABLED.Color() != "#4CAF50" {
		t.Fatalf("EnabledStatusENABLED = %+v", common.EnabledStatusENABLED.Option())
	}
	if common.EnabledStatusDISABLED.Code() != 0 || common.EnabledStatusDISABLED.Label() != "禁用" {
		t.Fatalf("EnabledStatusDISABLED = %+v", common.EnabledStatusDISABLED.Option())
	}
	if system.MenuType(1).Label() != "目录" {
		t.Fatalf("system.MenuType(1).Label() = %q", system.MenuType(1).Label())
	}
	if review.ReviewStatus(0).Label() != "待审核" {
		t.Fatalf("review.ReviewStatus(0).Label() = %q", review.ReviewStatus(0).Label())
	}
	if got := enum.ResolveAlias("sys_enabled_status"); got != "common.EnabledStatus" {
		t.Fatalf("ResolveAlias = %q", got)
	}
	if got := enum.Lookup("sys_enabled_status"); len(got) != 2 || fmt.Sprint(got[0].Value) != "1" {
		t.Fatalf("alias lookup = %+v", got)
	}
}

func TestPluginRegistration(t *testing.T) {
	const code = "plugin.UnitTestStatus"
	const alias = "sys_unit_test_status"
	defer func() {
		enum.Register(code, nil)
	}()
	enum.Register(code, []enum.Option{{Label: "测试中", Value: 1, Color: "#1890ff", Ext: json.RawMessage(`{}`)}})
	enum.RegisterAlias(alias, code)

	got := enum.Lookup(alias)
	if len(got) != 1 || got[0].Label != "测试中" {
		t.Fatalf("plugin enum lookup = %+v", got)
	}
	found := false
	for _, def := range enum.All() {
		if def.Code == code && def.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("plugin enum missing from All()")
	}
}
