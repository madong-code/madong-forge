// Package llm provides the native Go OpenAI-compatible client, model
// resolution and usage logging for the AI plugin (mirrors PHP
// service/ModelResolver.php and service/llm/AiLlmClient.php).
package llm

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/support"
)

// ModelContext carries the resolved model + provider connection details.
type ModelContext struct {
	ModelID        int64             `json:"model_id"`
	ModelCode      string            `json:"model_code"`
	ProviderID     int64             `json:"provider_id"`
	BaseURL        string            `json:"base_url"`
	APIKey         string            `json:"api_key"`
	TimeoutSeconds int               `json:"timeout_seconds"`
	Capabilities   map[string]any    `json:"capabilities"`
	Temperature    float64           `json:"temperature"`
	TopP           float64           `json:"top_p"`
	MaxOutput      int               `json:"max_output"`
	ContextWindow  int               `json:"context_window"`
	Protocol       string            `json:"protocol"`
	ExtraHeaders   map[string]string `json:"extra_headers"`
	RPM            int               `json:"rpm_limit"`
	PriceInput     float64           `json:"price_input"`
	PriceOutput    float64           `json:"price_output"`
}

type ToolCall struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Options struct {
	Temperature *float64
	TopP        *float64
	MaxTokens   *int
	MaxRuns     int
}

type CallResult struct {
	Content          string         `json:"content"`
	Reasoning        string         `json:"reasoning"`
	ToolCalls        []ToolCall     `json:"tool_calls"`
	PromptTokens     int            `json:"prompt_tokens"`
	CompletionTokens int            `json:"completion_tokens"`
	LatencyMs        int64          `json:"latency_ms"`
	Status           string         `json:"status"`
	Error            string         `json:"error"`
	Usage            map[string]any `json:"usage"`
}

// ErrModelNotConfigured mirrors PHP ai_model_not_configured.
var ErrModelNotConfigured = fmt.Errorf("ai_model_not_configured")

// ErrCapabilityMissing mirrors PHP ai_model_capability_missing.
var ErrCapabilityMissing = fmt.Errorf("ai_model_capability_missing")

// Resolve follows PHP precedence: explicit request model → agent model →
// scene binding → global default → first enabled model.
func Resolve(ctx context.Context, scene string, agentModelID, requestModelID int64,
	requireCapabilities []string, allowWebOnly bool) (ModelContext, error) {
	var model *models.Model
	for _, id := range []int64{requestModelID, agentModelID} {
		if id > 0 {
			if m, err := findEnabled(ctx, id); err == nil {
				model = m
				break
			}
		}
	}
	if model == nil && scene != "" {
		row, err := db.Table("ai_scene_model").WhereEq("scene", scene).First[models.SceneModel](ctx)
		if err == nil && row.ModelID > 0 {
			model, _ = findEnabled(ctx, row.ModelID)
		}
	}
	if model == nil {
		rows, err := db.Table("ai_model").WhereEq("status", 1).
			OrderByDesc("is_default").OrderBy("sort").OrderBy("id").Get[models.Model](ctx)
		if err == nil && len(rows) > 0 {
			model = &rows[0]
		}
	}
	if model == nil {
		return ModelContext{}, ErrModelNotConfigured
	}
	if allowWebOnly && model.AllowWeb != 1 {
		rows, err := db.Table("ai_model").WhereEq("status", 1).WhereEq("allow_web", 1).
			OrderBy("sort").OrderBy("id").Get[models.Model](ctx)
		if err != nil || len(rows) == 0 {
			return ModelContext{}, ErrModelNotConfigured
		}
		model = &rows[0]
	}
	provider, err := db.Table("ai_provider").WhereEq("id", model.ProviderID).WhereEq("status", 1).
		First[models.Provider](ctx)
	if err != nil || provider.ID == 0 {
		return ModelContext{}, ErrModelNotConfigured
	}
	caps := map[string]any{}
	_ = support.ParseJSON(support.StrOf(model.CapabilitiesJSON), &caps)
	for _, cap := range requireCapabilities {
		if support.Int64Of(caps[cap]) != 1 {
			return ModelContext{}, ErrCapabilityMissing
		}
	}
	headers := map[string]string{}
	_ = support.ParseJSON(support.StrOf(provider.ExtraHeadersJSON), &headers)
	apiKey, _ := (support.SecretBox{}).Decrypt(support.StrOf(provider.ApiKeyCipher))
	timeout := int(provider.TimeoutSeconds)
	if timeout <= 0 {
		timeout = 120
	}
	return ModelContext{
		ModelID: model.ID, ModelCode: model.ModelCode, ProviderID: provider.ID,
		BaseURL: provider.BaseURL, APIKey: apiKey, TimeoutSeconds: timeout,
		Capabilities: caps, Temperature: float64(model.Temperature), TopP: float64(model.TopP),
		MaxOutput: int(model.MaxOutput), ContextWindow: int(model.ContextWindow),
		Protocol: provider.Protocol, ExtraHeaders: headers, RPM: int(model.RpmLimit),
		PriceInput: float64(model.PriceInput), PriceOutput: float64(model.PriceOutput),
	}, nil
}

// ResolveEmbedding resolves the embedding model by scene or capability.
func ResolveEmbedding(ctx context.Context) (ModelContext, error) {
	row, err := db.Table("ai_scene_model").WhereEq("scene", "embed").First[models.SceneModel](ctx)
	if err == nil && row.ModelID > 0 {
		if m, err := findEnabled(ctx, row.ModelID); err == nil {
			return buildContext(ctx, m)
		}
	}
	rows, err := db.Table("ai_model").WhereEq("status", 1).OrderBy("sort").OrderBy("id").Get[models.Model](ctx)
	if err == nil {
		for i := range rows {
			caps := map[string]any{}
			_ = support.ParseJSON(support.StrOf(rows[i].CapabilitiesJSON), &caps)
			if support.Int64Of(caps["embedding"]) == 1 {
				return buildContext(ctx, &rows[i])
			}
		}
	}
	return ModelContext{}, ErrModelNotConfigured
}

func findEnabled(ctx context.Context, id int64) (*models.Model, error) {
	m, err := db.Table("ai_model").WhereEq("id", id).WhereEq("status", 1).First[models.Model](ctx)
	if err != nil || m.ID == 0 {
		return nil, ErrModelNotConfigured
	}
	return &m, nil
}

func buildContext(ctx context.Context, model *models.Model) (ModelContext, error) {
	provider, err := db.Table("ai_provider").WhereEq("id", model.ProviderID).WhereEq("status", 1).
		First[models.Provider](ctx)
	if err != nil || provider.ID == 0 {
		return ModelContext{}, ErrModelNotConfigured
	}
	caps := map[string]any{}
	_ = support.ParseJSON(support.StrOf(model.CapabilitiesJSON), &caps)
	headers := map[string]string{}
	_ = support.ParseJSON(support.StrOf(provider.ExtraHeadersJSON), &headers)
	apiKey, _ := (support.SecretBox{}).Decrypt(support.StrOf(provider.ApiKeyCipher))
	timeout := int(provider.TimeoutSeconds)
	if timeout <= 0 {
		timeout = 120
	}
	return ModelContext{
		ModelID: model.ID, ModelCode: model.ModelCode, ProviderID: provider.ID,
		BaseURL: provider.BaseURL, APIKey: apiKey, TimeoutSeconds: timeout,
		Capabilities: caps, Temperature: float64(model.Temperature), TopP: float64(model.TopP),
		MaxOutput: int(model.MaxOutput), ContextWindow: int(model.ContextWindow),
		Protocol: provider.Protocol, ExtraHeaders: headers, RPM: int(model.RpmLimit),
		PriceInput: float64(model.PriceInput), PriceOutput: float64(model.PriceOutput),
	}, nil
}

// VisionCapable uses the same model-code heuristics as PHP AiLlmClient.
func VisionCapable(modelCode string) bool {
	code := strings.ToLower(modelCode)
	for _, needle := range []string{
		"gpt-4o", "gpt-4.1", "gpt-5", "o3", "o4-", "qwen-vl", "qwen2.5-vl", "qwen3-vl",
		"qvq", "glm-4v", "glm-4.5v", "gemini", "claude-3", "claude-4",
		"doubao-vision", "doubao-1.5-vision", "hunyuan-vision", "grok-vision",
	} {
		if strings.Contains(code, needle) {
			return true
		}
	}
	return false
}

// Client speaks the OpenAI-compatible /chat/completions and /embeddings APIs.
type Client struct{}

func httpClient(timeoutS int) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if strings.EqualFold(os.Getenv("AI_HTTP_SSL_VERIFY"), "0") ||
		strings.EqualFold(os.Getenv("AI_HTTP_SSL_VERIFY"), "false") ||
		strings.EqualFold(os.Getenv("AI_HTTP_SSL_VERIFY"), "off") {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	if ca := os.Getenv("AI_HTTP_CA_BUNDLE"); ca != "" {
		if pool := caPool(ca); pool != nil {
			tr.TLSClientConfig = &tls.Config{RootCAs: pool}
		}
	}
	if timeoutS <= 0 {
		timeoutS = 120
	}
	return &http.Client{Transport: tr, Timeout: time.Duration(timeoutS) * time.Second}
}

func caPool(path string) *x509.CertPool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		return nil
	}
	return pool
}

func (Client) endpoint(m ModelContext, suffix string) string {
	base := strings.TrimRight(m.BaseURL, "/")
	if strings.HasSuffix(base, "/v1") || strings.HasSuffix(base, "/chat/completions") {
		if strings.HasSuffix(base, "/chat/completions") {
			return base
		}
		return base + suffix
	}
	return base + "/v1" + suffix
}

func buildPayload(m ModelContext, system string, messages []Message, tools []ToolSpec,
	opts Options, stream bool) map[string]any {
	temperature := m.Temperature
	if opts.Temperature != nil {
		temperature = *opts.Temperature
	}
	topP := m.TopP
	if opts.TopP != nil {
		topP = *opts.TopP
	}
	if topP <= 0 || topP > 1 {
		topP = 1
	}
	maxTokens := m.MaxOutput
	if opts.MaxTokens != nil {
		maxTokens = *opts.MaxTokens
	}
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	apiMessages := make([]map[string]any, 0, len(messages)+1)
	if system != "" {
		apiMessages = append(apiMessages, map[string]any{"role": "system", "content": system})
	}
	for _, msg := range messages {
		item := map[string]any{"role": msg.Role, "content": msg.Content}
		if msg.ToolCallID != "" {
			item["tool_call_id"] = msg.ToolCallID
		}
		if len(msg.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(msg.ToolCalls))
			for _, call := range msg.ToolCalls {
				args, _ := json.Marshal(call.Arguments)
				calls = append(calls, map[string]any{
					"id": call.ID, "type": "function",
					"function": map[string]any{"name": call.Name, "arguments": string(args)},
				})
			}
			item["tool_calls"] = calls
		}
		apiMessages = append(apiMessages, item)
	}
	payload := map[string]any{
		"model": m.ModelCode, "messages": apiMessages,
		"temperature": temperature, "top_p": topP, "max_tokens": maxTokens,
		"stream": stream,
	}
	if len(tools) > 0 {
		specs := make([]map[string]any, 0, len(tools))
		for _, tool := range tools {
			params := tool.Parameters
			if len(params) == 0 {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			specs = append(specs, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name": tool.Name, "description": tool.Description, "parameters": params,
				},
			})
		}
		payload["tools"] = specs
	}
	return payload
}

func doRequest(ctx context.Context, m ModelContext, url string, payload map[string]any) (*http.Response, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if m.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+m.APIKey)
	}
	for k, v := range m.ExtraHeaders {
		req.Header.Set(k, v)
	}
	return httpClient(m.TimeoutSeconds).Do(req)
}

// Chat performs a non-streaming completion.
func (Client) Chat(ctx context.Context, m ModelContext, system string, messages []Message,
	tools []ToolSpec, opts Options) (CallResult, error) {
	started := time.Now()
	payload := buildPayload(m, system, messages, tools, opts, false)
	resp, err := doRequest(ctx, m, (Client{}).endpoint(m, "/chat/completions"), payload)
	if err != nil {
		return CallResult{Status: "failed", Error: truncate(err.Error(), 200), LatencyMs: time.Since(started).Milliseconds()},
			fmt.Errorf("ai_model_upstream_error: %s", truncate(err.Error(), 200))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 400 {
		msg := truncate(strings.TrimSpace(string(body)), 200)
		return CallResult{Status: "failed", Error: msg, LatencyMs: time.Since(started).Milliseconds()},
			fmt.Errorf("ai_model_upstream_error: HTTP %d %s", resp.StatusCode, msg)
	}
	var decoded struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				Reasoning string `json:"reasoning_content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &decoded) != nil {
		return CallResult{Status: "failed", Error: "invalid_response", LatencyMs: time.Since(started).Milliseconds()},
			fmt.Errorf("ai_model_upstream_error: invalid_response")
	}
	res := CallResult{Status: "success", LatencyMs: time.Since(started).Milliseconds(),
		PromptTokens: decoded.Usage.PromptTokens, CompletionTokens: decoded.Usage.CompletionTokens,
		Usage: map[string]any{"prompt_tokens": decoded.Usage.PromptTokens, "completion_tokens": decoded.Usage.CompletionTokens}}
	if len(decoded.Choices) > 0 {
		msg := decoded.Choices[0].Message
		res.Content = msg.Content
		res.Reasoning = msg.Reasoning
		for _, call := range msg.ToolCalls {
			args := map[string]any{}
			_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
			res.ToolCalls = append(res.ToolCalls, ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: args})
		}
	}
	return res, nil
}

// Stream performs an SSE streaming completion and invokes onChunk for each
// gateway frame payload (type=content / reasoning / tool_call / done).
func (Client) Stream(ctx context.Context, m ModelContext, system string, messages []Message,
	tools []ToolSpec, opts Options, onChunk func(map[string]any)) (CallResult, error) {
	started := time.Now()
	payload := buildPayload(m, system, messages, tools, opts, true)
	resp, err := doRequest(ctx, m, (Client{}).endpoint(m, "/chat/completions"), payload)
	if err != nil {
		return CallResult{Status: "failed", Error: truncate(err.Error(), 200), LatencyMs: time.Since(started).Milliseconds()},
			fmt.Errorf("ai_model_upstream_error: %s", truncate(err.Error(), 200))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		msg := truncate(strings.TrimSpace(string(body)), 200)
		return CallResult{Status: "failed", Error: msg, LatencyMs: time.Since(started).Milliseconds()},
			fmt.Errorf("ai_model_upstream_error: HTTP %d %s", resp.StatusCode, msg)
	}
	res := CallResult{Status: "success"}
	toolBuf := map[int]*ToolCall{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Usage != nil {
			res.PromptTokens = chunk.Usage.PromptTokens
			res.CompletionTokens = chunk.Usage.CompletionTokens
		}
		for _, choice := range chunk.Choices {
			d := choice.Delta
			if d.Content != "" {
				res.Content += d.Content
				if onChunk != nil {
					onChunk(map[string]any{"type": "content", "delta": d.Content})
				}
			}
			if d.ReasoningContent != "" {
				res.Reasoning += d.ReasoningContent
				if onChunk != nil {
					onChunk(map[string]any{"type": "reasoning", "delta": d.ReasoningContent})
				}
			}
			for _, tc := range d.ToolCalls {
				entry := toolBuf[tc.Index]
				if entry == nil {
					entry = &ToolCall{}
					toolBuf[tc.Index] = entry
				}
				if tc.ID != "" {
					entry.ID = tc.ID
				}
				if tc.Function.Name != "" {
					entry.Name += tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					if entry.Arguments == nil {
						merged := tc.Function.Arguments
						_ = json.Unmarshal([]byte(merged), &entry.Arguments)
						entry.Arguments = map[string]any{"__partial": merged}
					} else if partial, ok := entry.Arguments["__partial"].(string); ok {
						entry.Arguments["__partial"] = partial + tc.Function.Arguments
					}
				}
			}
		}
	}
	indexes := make([]int, 0, len(toolBuf))
	for idx := range toolBuf {
		indexes = append(indexes, idx)
	}
	// sort indexes numerically
	for i := 0; i < len(indexes); i++ {
		for j := i + 1; j < len(indexes); j++ {
			if indexes[j] < indexes[i] {
				indexes[i], indexes[j] = indexes[j], indexes[i]
			}
		}
	}
	for _, idx := range indexes {
		call := toolBuf[idx]
		if partial, ok := call.Arguments["__partial"].(string); ok {
			args := map[string]any{}
			_ = json.Unmarshal([]byte(partial), &args)
			call.Arguments = args
		}
		if call.Arguments == nil {
			call.Arguments = map[string]any{}
		}
		if onChunk != nil {
			onChunk(map[string]any{
				"type": "tool_call", "id": call.ID, "code": call.Name,
				"name": call.Name, "args": call.Arguments,
				"risk_level": 0, "requires_confirm": false,
			})
		}
		res.ToolCalls = append(res.ToolCalls, *call)
	}
	res.LatencyMs = time.Since(started).Milliseconds()
	return res, nil
}

// Embed calls the OpenAI-compatible /embeddings endpoint.
func (Client) Embed(ctx context.Context, m ModelContext, inputs []string) ([][]float64, error) {
	url := strings.TrimRight(m.BaseURL, "/") + "/embeddings"
	resp, err := doRequest(ctx, m, url, map[string]any{"model": m.ModelCode, "input": inputs})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("embeddings HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	var decoded struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &decoded) != nil {
		return nil, fmt.Errorf("invalid embeddings response")
	}
	out := make([][]float64, 0, len(decoded.Data))
	for _, item := range decoded.Data {
		out = append(out, item.Embedding)
	}
	return out, nil
}

// LogUsage writes ai_llm_log (best effort, never blocking the caller).
func LogUsage(ctx context.Context, meta map[string]any, m ModelContext, res CallResult,
	scene, channel, status, errMsg string) {
	now := support.NowUnix()
	_ = db.Table("ai_llm_log").Insert(ctx, db.Values{
		"id":                snowflake.Next(),
		"tenant_id":         support.Int64Of(meta["tenant_id"]),
		"request_id":        support.StrOf(meta["request_id"]),
		"channel":           valueOr(channel, "web"),
		"scene":             scene,
		"user_type":         support.StrOf(meta["user_type"]),
		"user_id":           support.Int64Of(meta["user_id"]),
		"agent_id":          support.Int64Of(meta["agent_id"]),
		"conversation_id":   support.Int64Of(meta["conversation_id"]),
		"message_id":        support.Int64Of(meta["message_id"]),
		"task_id":           support.Int64Of(meta["task_id"]),
		"flow_run_id":       support.Int64Of(meta["flow_run_id"]),
		"card_id":           support.Int64Of(meta["card_id"]),
		"card_run_id":       support.Int64Of(meta["card_run_id"]),
		"provider_id":       m.ProviderID,
		"model_id":          m.ModelID,
		"model_code":        m.ModelCode,
		"prompt_tokens":     res.PromptTokens,
		"completion_tokens": res.CompletionTokens,
		"total_tokens":      res.PromptTokens + res.CompletionTokens,
		"latency_ms":        res.LatencyMs,
		"status":            valueOr(status, "success"),
		"error_msg":         support.Truncate(errMsg, 255),
		"created_at":        now,
	})
	_ = meta
	_ = aicfg.Static().Version
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
