// Package commands implements the AI plugin's console commands.
package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.laravel.com/db"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

var secretLineRe = regexp.MustCompile(`(?m)^AI_SECRET_KEY=(.*)$`)

// SecretCommand mirrors PHP app/command/SecretCommand.php (madong:ai:secret).
// Without --force it generates AI_SECRET_KEY when missing; with --force it
// rotates the key and re-encrypts every existing credential.
func SecretCommand(_ context.Context, args []string) error {
	force := false
	for _, arg := range args {
		if arg == "--force" || arg == "-f" {
			force = true
		}
	}
	box := support.SecretBox{}
	envFile := findEnvFile()
	if envFile == "" {
		return fmt.Errorf("无法确定 backend/.env 路径")
	}
	content := ""
	if raw, err := os.ReadFile(envFile); err == nil {
		content = string(raw)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf(".env 读取失败: %w", err)
	}
	match := secretLineRe.FindStringSubmatch(content)
	current := ""
	if len(match) == 2 {
		current = strings.TrimSpace(match[1])
	}
	if !force && current != "" {
		_ = os.Setenv("AI_SECRET_KEY", current)
		fmt.Println("AI_SECRET_KEY 已存在，本次未改动。使用 --force 可强制轮换并重新加密已有凭据。")
		return nil
	}
	secret, err := box.Generate()
	if err != nil {
		return err
	}
	rotate := force && current != "" && current != secret
	type cipherRow struct {
		table string
		id    int64
		field string
		plain string
	}
	var rows []cipherRow
	ctx := context.Background()
	if rotate {
		_ = os.Setenv("AI_SECRET_KEY", current)
		providers, err := db.Table("ai_provider").WhereContains("api_key_cipher", "enc:v1:").
			Get[models.Provider](ctx)
		if err == nil {
			for _, p := range providers {
				plain, err := box.Decrypt(support.StrOf(p.ApiKeyCipher))
				if err != nil {
					fmt.Printf("接入点 %s 的 API Key 无法用旧密钥解密，轮换后需重新填写\n", p.Name)
					continue
				}
				rows = append(rows, cipherRow{table: "ai_provider", id: p.ID, field: "api_key_cipher", plain: plain})
			}
		}
		rowsSetting, err := db.Table("ai_setting").WhereIn("key", setting.SecretKeys).
			Get[models.Setting](ctx)
		if err == nil {
			for _, s := range rowsSetting {
				if !box.IsCipher(support.StrOf(s.Value)) {
					continue
				}
				plain, err := box.Decrypt(support.StrOf(s.Value))
				if err != nil {
					fmt.Printf("设置 %s 无法用旧密钥解密，轮换后需重新填写\n", s.Key)
					continue
				}
				rows = append(rows, cipherRow{table: "ai_setting", id: s.ID, field: "value", plain: plain})
			}
		}
	}
	updated := content
	if len(match) == 2 {
		updated = secretLineRe.ReplaceAllString(content, "AI_SECRET_KEY="+secret)
	} else {
		if updated != "" && !strings.HasSuffix(updated, "\n") {
			updated += "\n"
		}
		updated += "AI_SECRET_KEY=" + secret + "\n"
	}
	if err := os.WriteFile(envFile, []byte(updated), 0o644); err != nil {
		return fmt.Errorf(".env 写入失败: %w", err)
	}
	_ = os.Setenv("AI_SECRET_KEY", secret)
	if rotate {
		failed := 0
		for _, row := range rows {
			cipher, err := box.Encrypt(row.plain)
			if err != nil {
				failed++
				continue
			}
			_, _ = db.Table(row.table).WhereEq("id", row.id).Update(ctx, db.Values{row.field: cipher})
		}
		if failed > 0 {
			fmt.Printf("有 %d 条凭据重新加密失败，请重新填写对应 API Key\n", failed)
		}
		fmt.Println("AI_SECRET_KEY 已轮换，已有凭据已用新密钥重新加密（密钥明文不输出）。")
	} else {
		fmt.Println("AI_SECRET_KEY 已生成并写入 .env（密钥明文不输出）。")
	}
	fmt.Println("请重启服务使新密钥生效。")
	return nil
}

func findEnvFile() string {
	cwd, _ := os.Getwd()
	candidates := []string{}
	for i := 0; i < 4; i++ {
		candidates = append(candidates, filepath.Join(cwd, ".env"))
		parent := filepath.Dir(cwd)
		if parent == cwd {
			break
		}
		cwd = parent
	}
	if base := os.Getenv("MADONG_BASE"); base != "" {
		candidates = append([]string{filepath.Join(base, ".env")}, candidates...)
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	if len(candidates) > 0 {
		return candidates[len(candidates)-1]
	}
	return ""
}

// EventNames mirrors PHP app/event/*.php getEventName().
var EventNames = []string{
	"ai.action.executed",
	"ai.card.finished",
	"ai.flow.finished",
	"ai.sandbox.finished",
	"ai.task.finished",
	"ai.usage.recorded",
}

// EventPayload is the normalized domain event envelope.
type EventPayload = map[string]any

// Dispatch publishes a domain event to the ai:event pub/sub channel.
func Dispatch(ctx context.Context, name string, payload EventPayload) {
	raw, err := json.Marshal(map[string]any{"event": name, "payload": payload, "ts": support.NowUnix()})
	if err != nil {
		return
	}
	_ = support.Store(ctx).Publish(ctx, "ai:event", string(raw))
}
