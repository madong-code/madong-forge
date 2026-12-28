package feature_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreplugin "madong/core/plugin"
	"madong/tests"
)

func TestPluginSyncExportAndBatchOperations(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	key := "feature_batch"
	paths := coreplugin.ResolvePaths("../..")
	t.Cleanup(func() {
		_ = os.RemoveAll(paths.PluginDir(key))
		_ = os.RemoveAll(filepath.Join(paths.RuntimeDir(), key+".zip"))
		_ = os.RemoveAll(filepath.Join(paths.RuntimeDir(), key+".release.json"))
	})
	_ = os.RemoveAll(paths.PluginDir(key))

	created := object(t, okData(t, auth.PostJSON("/adminapi/plugin/develop", map[string]any{
		"key":   key,
		"title": "Feature Batch",
		"desc":  "batch operations test",
	})))
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("missing plugin id: %v", created)
	}

	// 同步源
	synced := object(t, okData(t, auth.PostJSON("/adminapi/plugin/sync", map[string]any{
		"keys": []string{key},
	})))
	if synced["synced"] != float64(1) {
		t.Fatalf("sync source mismatch: %v", synced)
	}

	// Shared frontend also calls /plugin/{key}/check-environment.
	env := object(t, okData(t, auth.Get("/adminapi/plugin/"+key+"/check-environment").AssertOK()))
	if _, ok := env["paths"]; !ok {
		t.Fatalf("path-style check-environment missing paths: %v", env)
	}

	// 导出 zip 二进制流
	exported := auth.Get("/adminapi/plugin/" + key + "/export").AssertOK()
	if !strings.HasPrefix(exported.Body, "PK") {
		t.Fatalf("export did not return zip bytes: %q", exported.Body[:min(len(exported.Body), 60)])
	}
	if !strings.Contains(exported.Header.Get("Content-Disposition"), key+".zip") {
		t.Fatalf("export missing attachment header: %v", exported.Header)
	}

	// 全选打包 zip + 安全下载
	batch := object(t, okData(t, auth.PostJSON("/adminapi/plugin/develop/batch-build", map[string]any{
		"keys": []string{key},
	})))
	file, _ := batch["file"].(string)
	downloadURL, _ := batch["download_url"].(string)
	if !strings.HasPrefix(file, "batch_") || !strings.HasSuffix(file, ".zip") || downloadURL == "" {
		t.Fatalf("batch build response mismatch: %v", batch)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(paths.RuntimeDir(), file)) })
	downloaded := auth.Get(downloadURL).AssertOK()
	if !strings.HasPrefix(downloaded.Body, "PK") {
		t.Fatalf("batch download did not return zip bytes: %q", downloaded.Body[:min(len(downloaded.Body), 60)])
	}
	traversal := auth.Get("/adminapi/plugin/batch-download?file=../go.mod").AssertOK()
	if !strings.Contains(traversal.Body, "非法的打包文件名") {
		t.Fatalf("batch download must reject traversal: %s", traversal.Body)
	}

	// 批量安装 / 卸载
	install := auth.PostJSON("/adminapi/plugin/batch-install?keys="+key, map[string]any{}).AssertOK()
	if !strings.Contains(install.Body, "event:") || !strings.Contains(install.Body, "批量安装完成") {
		t.Fatalf("batch install expected SSE completion, got: %s", install.Body)
	}
	uninstall := auth.PostJSON("/adminapi/plugin/batch-uninstall?keys="+key, map[string]any{}).AssertOK()
	if !strings.Contains(uninstall.Body, "event:") || !strings.Contains(uninstall.Body, "批量卸载完成") {
		t.Fatalf("batch uninstall expected SSE completion, got: %s", uninstall.Body)
	}

	okData(t, auth.Delete("/adminapi/plugin/develop/"+id).AssertOK())
}
