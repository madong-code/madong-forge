// Package sandbox mirrors PHP app/service/sandbox/*: a Docker-backed code
// runner driven by ai_setting runtime settings, plus SandboxManager status
// transitions, artifact capture and job polling.
package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	aset "madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

// Settings are the sandbox runtime knobs from ai_setting.
type Settings struct {
	Enabled        bool
	Image          string
	TimeoutS       int
	MemoryMb       int
	CPUs           int
	PidsLimit      int
	Network        string
	MaxOutputBytes int
}

// LoadSettings reads sandbox settings with the same defaults as config/ai.json.
func LoadSettings(ctx context.Context) Settings {
	get := func(key, fallback string) string { return aset.Get(ctx, key, fallback) }
	getInt := func(key string, fallback int) int { return aset.GetInt(ctx, key, fallback) }
	maxKB := getInt("sandbox_max_output_kb", 100)
	if maxKB < 1 {
		maxKB = 100
	}
	network := get("sandbox_network", "0")
	if network != "0" {
		network = "0"
	}
	return Settings{
		Enabled:        get("sandbox_enabled", "0") == "1",
		Image:          get("sandbox_python_image", "python:3.11-alpine"),
		TimeoutS:       getInt("sandbox_timeout_s", 30),
		MemoryMb:       getInt("sandbox_memory_mb", 256),
		CPUs:           getInt("sandbox_cpus", 1),
		PidsLimit:      getInt("sandbox_pids_limit", 64),
		Network:        network,
		MaxOutputBytes: maxKB * 1024,
	}
}

// ErrSandboxDisabled mirrors PHP "沙盒执行未启用或运行时不可用".
var ErrSandboxDisabled = errors.New("沙盒执行未启用或运行时不可用")

// RunnerJob carries the resolved execution parameters for one container.
type RunnerJob struct {
	JobID          string
	TenantID       int64
	Language       string
	Code           string
	TimeoutS       int
	MemoryMb       int
	CPUs           int
	PidsLimit      int
	Network        string
	Image          string
	MaxOutputBytes int
	WorkDir        string
	OutputDir      string
	CancelProbe    func() bool
}

// RunResult mirrors DockerSandboxRunner::run()'s associative result.
type RunResult struct {
	Status          string `json:"status"`
	ExitCode        *int64 `json:"exit_code"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	DurationMs      int64  `json:"duration_ms"`
	Error           string `json:"error"`
	OutputTruncated int64  `json:"output_truncated"`
}

// DockerSandboxRunner executes Python code inside a locked-down Docker
// container, mirroring PHP DockerSandboxRunner.
type DockerSandboxRunner struct{}

const capabilityKey = "ai:capability:sandbox"

// Available checks the 60s-cached Docker capability flag then `docker version`.
func (DockerSandboxRunner) Available(ctx context.Context) bool {
	store := support.Store(ctx)
	if raw, ok, err := store.Get(ctx, capabilityKey); err == nil && ok {
		return raw == "1"
	}
	ok := false
	out, err := exec.CommandContext(ctx, "docker", "version", "--format", "{{.Server.Version}}").CombinedOutput()
	if err == nil && len(bytes.TrimSpace(out)) > 0 {
		ok = true
	}
	_ = store.Set(ctx, capabilityKey, boolInt(ok), 60*time.Second)
	return ok
}

func boolInt(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// Run executes the job's work/main.py inside a Docker container.
func (r DockerSandboxRunner) Run(ctx context.Context, job RunnerJob) (RunResult, error) {
	s := LoadSettings(ctx)
	if job.TimeoutS <= 0 {
		job.TimeoutS = s.TimeoutS
	}
	if job.MemoryMb <= 0 {
		job.MemoryMb = s.MemoryMb
	}
	if job.CPUs <= 0 {
		job.CPUs = s.CPUs
	}
	if job.PidsLimit <= 0 {
		job.PidsLimit = s.PidsLimit
	}
	if job.MaxOutputBytes <= 0 {
		job.MaxOutputBytes = s.MaxOutputBytes
	}
	if job.Image == "" {
		job.Image = s.Image
	}
	if job.WorkDir == "" {
		job.WorkDir = (support.ArtifactStorage{}).Abs("runtime/ai/sandbox/" + job.JobID)
	}
	network := "none"
	if job.Network != "" && job.Network != "0" {
		network = job.Network
	}
	name := "lk-sb-" + job.JobID
	args := []string{
		"run", "--rm", "--name", name,
		"--network", network,
		"--memory", strconv.Itoa(job.MemoryMb) + "m",
		"--cpus", strconv.Itoa(job.CPUs),
		"--pids-limit", strconv.Itoa(job.PidsLimit),
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--user", "65534:65534",
		"--read-only", "--tmpfs", "/tmp:rw,size=64m",
		"-v", job.WorkDir + ":/workspace:rw", "-w", "/workspace",
		job.Image, "python3", "/workspace/work/main.py",
	}
	started := time.Now()
	stdout, stderr, exitCode, timedOut, cancelled, startErr := runProcess(ctx, args, job.TimeoutS, name, job.CancelProbe)
	duration := time.Since(started).Milliseconds()
	if startErr != nil {
		return RunResult{
			Status: "failed", ExitCode: int64Ptr(-1), Stdout: truncateBytes(stdout, job.MaxOutputBytes),
			Stderr: truncateBytes(stderr, job.MaxOutputBytes), DurationMs: duration,
			Error: startErr.Error(),
		}, nil
	}
	stdout, trunc1 := truncateBytesFlag(stdout, job.MaxOutputBytes)
	stderr, trunc2 := truncateBytesFlag(stderr, job.MaxOutputBytes)
	status := "failed"
	errMsg := "代码执行失败"
	switch {
	case timedOut:
		status, errMsg = "timeout", "代码执行超时"
	case cancelled:
		status, errMsg = "cancelled", "已取消"
	case exitCode == 0:
		status, errMsg = "success", ""
	}
	return RunResult{
		Status: status, ExitCode: int64Ptr(int64(exitCode)),
		Stdout: stdout, Stderr: stderr, DurationMs: duration, Error: errMsg,
		OutputTruncated: boolInt64(trunc1 || trunc2),
	}, nil
}

// runProcess polls a Docker child process until exit, timeout or cancellation.
func runProcess(ctx context.Context, args []string, timeoutS int, containerName string,
	probe func() bool) (stdout, stderr string, exitCode int, timedOut, cancelled bool, err error) {
	cmd := exec.Command("docker", args...)
	var outBuf, errBuf safeBuffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err = cmd.Start(); err != nil {
		return "", "", -1, false, false, err
	}
	if timeoutS <= 0 {
		timeoutS = 30
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	started := time.Now()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	waitErr := error(nil)
loop:
	for {
		select {
		case waitErr = <-done:
			break loop
		case <-ctx.Done():
			cancelled = true
			break loop
		case <-ticker.C:
			if time.Since(started) > time.Duration(timeoutS)*time.Second {
				timedOut = true
				break loop
			}
			if probe != nil && probe() {
				cancelled = true
				break loop
			}
		}
	}
	if timedOut || cancelled {
		kill := exec.Command("docker", "kill", containerName)
		_ = kill.Run()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else if exitCode == 0 {
			exitCode = -1
		}
	}
	return outBuf.String(), errBuf.String(), exitCode, timedOut, cancelled, nil
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func truncateBytes(s string, max int) string {
	out, _ := truncateBytesFlag(s, max)
	return out
}

// truncateBytesFlag limits a string to at most max UTF-8 bytes without
// splitting a rune and reports whether truncation happened.
func truncateBytesFlag(s string, max int) (string, bool) {
	if max <= 0 || len(s) <= max {
		return s, false
	}
	end := max
	for end > 0 && !utf8RuneStart(s[end]) {
		end--
	}
	return s[:end], true
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }

func int64Ptr(v int64) *int64 { return &v }

func boolInt64(v bool) int64 {
	if v {
		return 1
	}
	return 0
}

// SandboxManager mirrors PHP SandboxManager: queued -> running -> terminal,
// artifact capture and downstream resume dispatch.
type SandboxManager struct{}

// PollJob reads the current sandbox job row.
func (SandboxManager) PollJob(ctx context.Context, jobID int64) (models.SandboxJob, error) {
	return db.Table("ai_sandbox_job").WhereEq("id", jobID).First[models.SandboxJob](ctx)
}

// PollStatus returns the status of a job, or "" when not found.
func (m SandboxManager) PollStatus(ctx context.Context, jobID int64) string {
	job, err := m.PollJob(ctx, jobID)
	if err != nil {
		return ""
	}
	return job.Status
}

// IsCancelled reports whether ai:cancel:sandbox:{jobId} is set.
func IsCancelled(ctx context.Context, jobID string) bool {
	ok, _ := support.Store(ctx).Exists(ctx, "ai:cancel:sandbox:"+jobID)
	return ok
}

// RunJob executes a queued sandbox job end-to-end.
func (m SandboxManager) RunJob(ctx context.Context, jobID int64) error {
	idStr := strconv.FormatInt(jobID, 10)
	model, err := db.Table("ai_sandbox_job").WhereEq("id", jobID).First[models.SandboxJob](ctx)
	if err != nil || model.ID == 0 {
		return nil
	}
	now := support.NowUnix()
	if IsCancelled(ctx, idStr) {
		_, _ = db.Table("ai_sandbox_job").WhereEq("id", jobID).Update(ctx, db.Values{
			"status": "cancelled", "error_msg": "已取消", "finished_at": now, "updated_at": now,
		})
		model.Status = "cancelled"
		model.ErrorMsg = "已取消"
		m.finish(ctx, model)
		return nil
	}
	affected, err := db.Table("ai_sandbox_job").WhereEq("id", jobID).WhereEq("status", "queued").Update(ctx, db.Values{
		"status": "running", "driver": "docker", "started_at": now, "updated_at": now,
	})
	if err != nil || affected == 0 {
		return err
	}
	model.Status = "running"
	model.Driver = "docker"
	model.StartedAt = &now

	workDir := (support.ArtifactStorage{}).Abs("runtime/ai/sandbox/" + idStr)
	outputDir := filepath.Join(workDir, "output")
	for _, sub := range []string{"work", "output", "input"} {
		if err := os.MkdirAll(filepath.Join(workDir, sub), 0o755); err != nil {
			return m.failJob(ctx, model, err.Error())
		}
	}
	if err := os.WriteFile(filepath.Join(workDir, "work", "main.py"), []byte(model.Code), 0o644); err != nil {
		return m.failJob(ctx, model, err.Error())
	}
	settings := LoadSettings(ctx)
	policy := map[string]any{}
	_ = support.ParseJSON(support.StrOf(model.PolicyJSON), &policy)
	if !settings.Enabled || !(DockerSandboxRunner{}).Available(ctx) {
		return m.failJob(ctx, model, ErrSandboxDisabled.Error())
	}
	getInt := func(key string, def int) int {
		if v, ok := policy[key]; ok {
			if n := support.Int64Of(v); n > 0 {
				return int(n)
			}
		}
		return def
	}
	getStr := func(key, def string) string {
		if v, ok := policy[key]; ok && support.StrOf(v) != "" {
			return support.StrOf(v)
		}
		return def
	}
	job := RunnerJob{
		JobID:          idStr,
		TenantID:       model.TenantID,
		Language:       model.Language,
		Code:           model.Code,
		TimeoutS:       getInt("timeout_s", settings.TimeoutS),
		MemoryMb:       getInt("memory_mb", settings.MemoryMb),
		CPUs:           getInt("cpus", settings.CPUs),
		PidsLimit:      getInt("pids_limit", settings.PidsLimit),
		Network:        settings.Network,
		Image:          getStr("image", settings.Image),
		MaxOutputBytes: getInt("max_output_kb", settings.MaxOutputBytes/1024) * 1024,
		WorkDir:        workDir,
		OutputDir:      outputDir,
		CancelProbe:    func() bool { return IsCancelled(ctx, idStr) },
	}
	res, runErr := (DockerSandboxRunner{}).Run(ctx, job)
	if runErr != nil {
		return m.failJob(ctx, model, support.Truncate(runErr.Error(), 250))
	}
	finished := support.NowUnix()
	_, _ = db.Table("ai_sandbox_job").WhereEq("id", jobID).Update(ctx, db.Values{
		"status": res.Status, "exit_code": res.ExitCode,
		"stdout": res.Stdout, "stderr": res.Stderr,
		"output_truncated": res.OutputTruncated, "duration_ms": res.DurationMs,
		"error_msg": res.Error, "finished_at": finished, "updated_at": finished,
	})
	model.Status = res.Status
	model.ExitCode = res.ExitCode
	model.Stdout = &res.Stdout
	model.Stderr = &res.Stderr
	model.DurationMs = res.DurationMs
	model.ErrorMsg = res.Error
	model.FinishedAt = &finished
	artifacts := collectArtifacts(ctx, model, outputDir)
	raw, _ := json.Marshal(artifacts)
	_, _ = db.Table("ai_sandbox_job").WhereEq("id", jobID).Update(ctx, db.Values{
		"artifacts_json": string(raw), "updated_at": support.NowUnix(),
	})
	model.ArtifactsJSON = ptrString(string(raw))
	m.finish(ctx, model)
	return nil
}

func (m SandboxManager) failJob(ctx context.Context, model models.SandboxJob, msg string) error {
	now := support.NowUnix()
	_, err := db.Table("ai_sandbox_job").WhereEq("id", model.ID).Update(ctx, db.Values{
		"status": "failed", "error_msg": support.Truncate(msg, 250),
		"finished_at": now, "updated_at": now,
	})
	model.Status = "failed"
	model.ErrorMsg = msg
	m.finish(ctx, model)
	return err
}

func (m SandboxManager) finish(ctx context.Context, model models.SandboxJob) {
	queue := config.Static().Queue.Agent
	if queue == "" {
		queue = "ai:agent"
	}
	flowQueue := config.Static().Queue.Flow
	if flowQueue == "" {
		flowQueue = "ai:flow"
	}
	(support.AuditLogger{}).Log(ctx, "ai.sandbox.finished", "sandbox_job",
		strconv.FormatInt(model.ID, 10), map[string]any{
			"source": model.Source, "status": model.Status,
			"task_id": model.TaskID, "flow_run_id": model.FlowRunID,
		}, model.Status, model.DurationMs, support.AiRequestContext{
			TenantID: model.TenantID, Channel: "admin", UserType: model.UserType,
			UserID: model.UserID, VisitorID: model.VisitorID,
		}, "", model.ErrorMsg)
	switch model.Source {
	case "task":
		_ = Enqueue(ctx, queue, map[string]any{
			"type": "task_resume", "task_id": strconv.FormatInt(model.TaskID, 10),
			"step_id":        strconv.FormatInt(model.TaskStepID, 10),
			"sandbox_job_id": strconv.FormatInt(model.ID, 10),
		})
	case "flow":
		_ = Enqueue(ctx, flowQueue, map[string]any{
			"run_id": strconv.FormatInt(model.FlowRunID, 10),
			"resume": map[string]any{
				"node_id": model.FlowNodeID, "job_id": strconv.FormatInt(model.ID, 10),
			},
		})
	}
}

// Enqueue publishes a JSON payload onto a Redis-backed queue.
func Enqueue(ctx context.Context, queue string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return support.Store(ctx).RPush(ctx, queue, string(raw))
}

func collectArtifacts(ctx context.Context, job models.SandboxJob, outputDir string) []map[string]any {
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		return []map[string]any{}
	}
	spaceID, projectID := resolveOwnership(ctx, job.TaskID)
	storage := support.ArtifactStorage{}
	artifacts := []map[string]any{}
	for _, entry := range entries {
		if len(artifacts) >= 5 {
			break
		}
		if entry.IsDir() {
			continue
		}
		abs := filepath.Join(outputDir, entry.Name())
		info, err := entry.Info()
		if err != nil || info.Size() > 10*1024*1024 {
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		ext = strings.TrimPrefix(ext, ".")
		rel := fmt.Sprintf("runtime/ai/files/%d/artifacts/%s/%s_%s",
			job.TenantID, time.Now().Format("200601"), support.RandomHex(6), name)
		if err := storage.Put(rel, raw); err != nil {
			continue
		}
		now := support.NowUnix()
		fileID := snowflake.Next()
		mimeType := mime.TypeByExtension("." + ext)
		if mimeType == "" {
			mimeType = httpContentType(raw)
		}
		artifactType := "text"
		switch {
		case ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "gif" || ext == "webp":
			artifactType = "image"
		case ext == "csv":
			artifactType = "table"
		case ext == "json":
			artifactType = "json"
		case ext == "html":
			artifactType = "html"
		}
		vals := db.Values{
			"id": fileID, "tenant_id": job.TenantID,
			"user_type": job.UserType, "user_id": job.UserID, "visitor_id": job.VisitorID,
			"name": name, "kind": "artifact", "artifact_type": artifactType,
			"mime": mimeType, "ext": ext, "size": int64(len(raw)), "path": rel,
			"sha256": sha256Hex(raw), "space_id": spaceID, "project_id": projectID,
			"version": 1, "last_access_at": now, "task_id": job.TaskID, "step_id": job.TaskStepID,
			"parse_status": "ready", "status": 1, "created_at": now, "updated_at": now,
		}
		if err := db.Table("ai_file").Insert(ctx, vals); err != nil {
			storage.Delete(rel)
			continue
		}
		artifacts = append(artifacts, map[string]any{
			"file_id": strconv.FormatInt(fileID, 10), "name": name, "size": int64(len(raw)),
		})
	}
	return artifacts
}

func resolveOwnership(ctx context.Context, taskID int64) (spaceID, projectID int64) {
	if taskID <= 0 {
		return 0, 0
	}
	task, err := db.Table("ai_task").WhereEq("id", taskID).First[models.Task](ctx)
	if err != nil || task.ConversationID <= 0 {
		return 0, 0
	}
	conv, err := db.Table("ai_conversation").WhereEq("id", task.ConversationID).First[models.Conversation](ctx)
	if err != nil {
		return 0, 0
	}
	return conv.SpaceID, conv.ProjectID
}

func ptrString(s string) *string { return &s }

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func httpContentType(raw []byte) string {
	if len(raw) == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(raw[:min(len(raw), 512)])
}
