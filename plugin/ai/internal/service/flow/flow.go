// Package flow implements the AI plugin's flow graph validator, execution
// engine, trigger-by-code contract and queue dispatch, mirroring PHP
// app/service/flow/FlowGraphValidator.php, app/engine/FlowExecutor.php and
// app/service/FlowTriggerService.php.
package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/realtime"
	llm "madong/plugin/ai/internal/service/llm"
	"madong/plugin/ai/internal/support"
)

// ---------------------------------------------------------------------------
// FlowGraphValidator (PHP app/service/flow/FlowGraphValidator.php)
// ---------------------------------------------------------------------------

// Issue is one topology or configuration finding. Key names match the PHP
// validator and the Vue Flow designer's TopoIssue contract.
type Issue struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	NodeID  string `json:"node_id,omitempty"`
	EdgeID  string `json:"edge_id,omitempty"`
}

// NodeKinds matches PHP FlowGraphValidator::NODE_KINDS and the frontend
// designer's NODE_KINDS list.
var NodeKinds = []string{
	"start", "llm", "knowledge", "tool", "condition", "delay",
	"set", "template", "confirm", "http", "end",
}

const MaxNodes = 30

var (
	validNodeKinds = func() map[string]bool {
		m := map[string]bool{}
		for _, k := range NodeKinds {
			m[k] = true
		}
		return m
	}()
	variableRe     = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)
	unsafeVarKeyRe = regexp.MustCompile(`[^a-zA-Z0-9_]`)
	codeRe         = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{1,63}$`)
	httpURLRe      = regexp.MustCompile(`(?i)^(https?://|\{\{)`)
	httpHostRe     = regexp.MustCompile(`(?i)^https?://([^/]+)`)
)

// ParseGraph decodes graph_json / graph input into a Vue Flow graph object.
// An empty string yields an empty graph; a non-object JSON string is an error.
func ParseGraph(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{"nodes": []any{}, "edges": []any{}}, nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil, errors.New("流程图数据不是合法的 JSON 对象")
	}
	m, ok := decoded.(map[string]any)
	if !ok {
		return nil, errors.New("流程图数据不是合法的 JSON 对象")
	}
	return m, nil
}

// ParseGraphInput mirrors FlowController::parseGraphInput: accepts graph as an
// object or graph_json as a JSON string, defaulting to an empty graph.
func ParseGraphInput(in map[string]any) (map[string]any, error) {
	if g, ok := in["graph"].(map[string]any); ok {
		return g, nil
	}
	if g, ok := in["graph_json"].(string); ok && strings.TrimSpace(g) != "" {
		return ParseGraph(g)
	}
	return map[string]any{"nodes": []any{}, "edges": []any{}}, nil
}

// Issues validates a graph, returning structured errors (reject on save) and
// warnings (draft may be saved, shown before publishing).
func Issues(graph map[string]any) []Issue {
	issues := []Issue{}
	add := func(level, message, nodeID, edgeID string) {
		item := Issue{Level: level, Message: message}
		if nodeID != "" {
			item.NodeID = nodeID
		}
		if edgeID != "" {
			item.EdgeID = edgeID
		}
		issues = append(issues, item)
	}

	nodes := support.SliceOf(graph["nodes"])
	edges := support.SliceOf(graph["edges"])
	if len(nodes) == 0 {
		add("error", "流程至少需要开始与结束节点", "", "")
		return issues
	}
	if len(nodes) > MaxNodes {
		add("error", "节点数不能超过 "+strconv.Itoa(MaxNodes), "", "")
	}

	nodeMap := map[string]map[string]any{}
	order := []string{}
	for _, raw := range nodes {
		n, ok := raw.(map[string]any)
		if !ok {
			add("error", "节点结构不合法", "", "")
			continue
		}
		id := support.StrOf(n["id"])
		nodeType := support.StrOf(n["type"])
		if id == "" {
			add("error", "存在空节点 ID", "", "")
			continue
		}
		if _, exists := nodeMap[id]; exists {
			add("error", "节点 ID 重复："+id, id, "")
		} else {
			order = append(order, id)
		}
		nodeMap[id] = n
		if !validNodeKinds[nodeType] {
			add("error", "未知节点类型："+nodeType, id, "")
		}
	}

	startIDs := []string{}
	endIDs := []string{}
	for _, id := range order {
		t := support.StrOf(nodeMap[id]["type"])
		if t == "start" {
			startIDs = append(startIDs, id)
		}
		if t == "end" {
			endIDs = append(endIDs, id)
		}
	}
	if len(startIDs) != 1 {
		add("error", "必须有且仅有一个开始节点（当前 "+strconv.Itoa(len(startIDs))+" 个）", "", "")
	}
	if len(endIDs) != 1 {
		add("error", "必须有且仅有一个结束节点（当前 "+strconv.Itoa(len(endIDs))+" 个）", "", "")
	}

	outMap := map[string][]map[string]any{}
	inMap := map[string][]map[string]any{}
	seenPair := map[string]bool{}
	for idx, raw := range edges {
		e, ok := raw.(map[string]any)
		if !ok {
			add("error", "连线结构不合法", "", "")
			continue
		}
		source := support.StrOf(e["source"])
		target := support.StrOf(e["target"])
		edgeID := support.StrOf(e["id"])
		if edgeID == "" {
			edgeID = "edge-" + strconv.Itoa(idx)
		}
		if _, ok := nodeMap[source]; !ok {
			add("error", "连线指向不存在的节点", "", edgeID)
			continue
		}
		if _, ok := nodeMap[target]; !ok {
			add("error", "连线指向不存在的节点", "", edgeID)
			continue
		}
		if source == target {
			add("error", "不允许节点自连", source, edgeID)
		}
		handle := support.StrOf(e["sourceHandle"])
		pairKey := source + "->" + target + ":" + handle
		if seenPair[pairKey] {
			add("error", "存在重复连线", "", edgeID)
		}
		seenPair[pairKey] = true
		outMap[source] = append(outMap[source], e)
		inMap[target] = append(inMap[target], e)
	}

	startID := ""
	if len(startIDs) > 0 {
		startID = startIDs[0]
	}
	endID := ""
	if len(endIDs) > 0 {
		endID = endIDs[0]
	}
	if startID != "" && len(inMap[startID]) > 0 {
		add("error", "开始节点不能有入边", startID, "")
	}
	if endID != "" && len(outMap[endID]) > 0 {
		add("error", "结束节点不能有出边", endID, "")
	}

	for _, id := range order {
		nodeType := support.StrOf(nodeMap[id]["type"])
		out := outMap[id]
		if nodeType == "condition" {
			handles := map[string]bool{}
			dupTrue, dupFalse := 0, 0
			for _, e := range out {
				h := support.StrOf(e["sourceHandle"])
				handles[h] = true
				if h == "true" {
					dupTrue++
				}
				if h == "false" {
					dupFalse++
				}
			}
			if !handles["true"] || !handles["false"] {
				add("error", "条件分支必须同时配置 true 与 false 两条出边", id, "")
			}
			if dupTrue > 1 || dupFalse > 1 {
				add("error", "条件分支的 true/false 分支只能各有一条出边", id, "")
			}
			for _, e := range out {
				h := support.StrOf(e["sourceHandle"])
				if h != "" && h != "true" && h != "false" {
					add("error", "条件分支出边必须标记为 true 或 false", id, support.StrOf(e["id"]))
				}
			}
		} else if nodeType != "end" && len(out) > 1 {
			add("error", "普通节点最多只能有一条出边", id, "")
		}
	}

	// Forward reachability: start -> all nodes.
	if startID != "" {
		reachable := map[string]bool{}
		stack := []string{startID}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if reachable[cur] {
				continue
			}
			reachable[cur] = true
			for _, e := range outMap[cur] {
				t := support.StrOf(e["target"])
				if !reachable[t] {
					stack = append(stack, t)
				}
			}
		}
		for _, id := range order {
			if !reachable[id] {
				add("error", "节点「"+nodeLabel(nodeMap[id], id)+"」从开始节点不可达", id, "")
			}
		}
	}
	// Reverse reachability: all nodes -> end.
	if endID != "" {
		canReachEnd := map[string]bool{}
		stack := []string{endID}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if canReachEnd[cur] {
				continue
			}
			canReachEnd[cur] = true
			for _, e := range inMap[cur] {
				s := support.StrOf(e["source"])
				if !canReachEnd[s] {
					stack = append(stack, s)
				}
			}
		}
		for _, id := range order {
			if !canReachEnd[id] {
				add("error", "节点「"+nodeLabel(nodeMap[id], id)+"」无法到达结束节点", id, "")
			}
		}
	}

	// Cycle detection (three-colour DFS).
	color := map[string]int{}
	hasCycle := false
	var dfs func(string)
	dfs = func(id string) {
		color[id] = 1
		for _, e := range outMap[id] {
			target := support.StrOf(e["target"])
			switch color[target] {
			case 1:
				hasCycle = true
				add("error", "流程图中存在环，请检查连线", id, "")
			case 0:
				dfs(target)
			}
		}
		color[id] = 2
	}
	for _, id := range order {
		if color[id] == 0 {
			dfs(id)
		}
	}
	if hasCycle && !hasMessage(issues, "环") {
		add("error", "流程图中存在环", "", "")
	}

	// Configuration completeness warnings.
	knownVars := map[string]bool{}
	for _, id := range order {
		if support.StrOf(nodeMap[id]["type"]) == "start" {
			for _, inp := range support.SliceOf(support.MapOf(nodeMap[id]["config"])["inputs"]) {
				m := support.MapOf(inp)
				if key := support.StrOf(m["key"]); key != "" {
					knownVars[key] = true
				}
			}
		}
	}
	for _, id := range order {
		node := nodeMap[id]
		nodeType := support.StrOf(node["type"])
		cfg := support.MapOf(node["config"])
		label := nodeLabel(node, id)
		switch nodeType {
		case "llm":
			if strings.TrimSpace(support.StrOf(cfg["prompt"])) == "" {
				add("warning", "节点「"+label+"」未填写 Prompt", id, "")
			}
		case "knowledge":
			if strings.TrimSpace(support.StrOf(cfg["query"])) == "" {
				add("warning", "节点「"+label+"」未填写检索问题", id, "")
			}
		case "tool":
			if strings.TrimSpace(support.StrOf(cfg["tool_code"])) == "" {
				add("warning", "节点「"+label+"」未选择工具", id, "")
			}
		case "confirm":
			if strings.TrimSpace(support.StrOf(cfg["content"])) == "" {
				add("warning", "节点「"+label+"」未填写确认内容", id, "")
			}
		case "http":
			rawURL := strings.TrimSpace(support.StrOf(cfg["url"]))
			if rawURL == "" {
				add("warning", "节点「"+label+"」未填写请求地址", id, "")
			} else if !httpURLRe.MatchString(rawURL) {
				add("warning", "节点「"+label+"」请求地址需以 http(s):// 开头", id, "")
			} else if m := httpHostRe.FindStringSubmatch(rawURL); len(m) > 1 && isUnsafeLiteralHost(m[1]) {
				add("warning", "节点「"+label+"」请求地址不允许访问本机或内网地址", id, "")
			}
		case "set":
			if strings.TrimSpace(support.StrOf(cfg["variable"])) == "" {
				add("warning", "节点「"+label+"」未设置变量名", id, "")
			}
		case "template":
			if strings.TrimSpace(support.StrOf(cfg["template"])) == "" {
				add("warning", "节点「"+label+"」未填写模板内容", id, "")
			}
		}
		if nodeType == "http" || nodeType == "knowledge" || nodeType == "llm" || nodeType == "template" || nodeType == "tool" {
			key := strings.TrimSpace(support.StrOf(cfg["output_key"]))
			if key != "" {
				knownVars[key] = true
			} else if nodeType != "tool" {
				add("warning", "节点「"+label+"」未设置输出变量键", id, "")
			}
		}
		if nodeType == "set" {
			key := unsafeVarKeyRe.ReplaceAllString(support.StrOf(cfg["variable"]), "")
			if key != "" {
				knownVars[key] = true
			}
		}
	}

	// Unreferenced variable warnings.
	for _, id := range order {
		node := nodeMap[id]
		nodeType := support.StrOf(node["type"])
		cfg := support.MapOf(node["config"])
		label := nodeLabel(node, id)
		texts := []string{}
		switch nodeType {
		case "llm":
			texts = append(texts, support.StrOf(cfg["prompt"]))
		case "knowledge":
			texts = append(texts, support.StrOf(cfg["query"]))
		case "tool":
			if s, ok := cfg["args"].(string); ok {
				texts = append(texts, s)
			}
		case "confirm":
			texts = append(texts, support.StrOf(cfg["content"]))
		case "condition":
			texts = append(texts, support.StrOf(cfg["left"]), support.StrOf(cfg["right"]))
		case "http":
			texts = append(texts, support.StrOf(cfg["url"]), support.StrOf(cfg["body"]))
			if s, ok := cfg["headers"].(string); ok {
				texts = append(texts, s)
			}
		case "set":
			texts = append(texts, support.StrOf(cfg["value"]))
		case "template":
			texts = append(texts, support.StrOf(cfg["template"]))
		}
		for _, text := range texts {
			matches := variableRe.FindAllStringSubmatch(text, -1)
			if len(matches) == 0 {
				continue
			}
			seen := map[string]bool{}
			for _, m := range matches {
				name := m[1]
				if seen[name] || knownVars[name] {
					continue
				}
				seen[name] = true
				add("warning", "节点「"+label+"」引用了未定义变量 {{"+name+"}}", id, "")
			}
		}
	}
	return issues
}

// Errors returns the deduplicated error messages of Issues.
func Errors(graph map[string]any) []string { return messagesByLevel(Issues(graph), "error") }

// Warnings returns the deduplicated warning messages of Issues.
func Warnings(graph map[string]any) []string { return messagesByLevel(Issues(graph), "warning") }

func messagesByLevel(issues []Issue, level string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, issue := range issues {
		if issue.Level == level && !seen[issue.Message] {
			seen[issue.Message] = true
			out = append(out, issue.Message)
		}
	}
	return out
}

func nodeLabel(node map[string]any, fallback string) string {
	name := strings.TrimSpace(support.StrOf(node["name"]))
	if name != "" {
		return name
	}
	return fallback
}

func hasMessage(issues []Issue, needle string) bool {
	for _, issue := range issues {
		if strings.Contains(issue.Message, needle) {
			return true
		}
	}
	return false
}

func isUnsafeLiteralHost(hostPort string) bool {
	hostPort = strings.TrimSpace(hostPort)
	if strings.Contains(hostPort, "{{") {
		return false
	}
	host := hostPort
	if strings.HasPrefix(host, "[") {
		if pos := strings.IndexByte(host, ']'); pos >= 0 {
			host = host[1:pos]
		} else {
			host = host[1:]
		}
	} else {
		host = strings.Split(host, ":")[0]
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return !isPublicIP(ip)
	}
	return false
}

var privateV4Prefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

func isPublicIP(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		addr, ok := netip.AddrFromSlice(v4)
		if !ok {
			return false
		}
		for _, p := range privateV4Prefixes {
			if p.Contains(addr) {
				return false
			}
		}
		return true
	}
	if v6 := ip.To16(); v6 != nil {
		addr, ok := netip.AddrFromSlice(v6)
		if !ok || addr.Is4() {
			return false
		}
		if addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() ||
			addr.IsLinkLocalUnicast() || addr.IsInterfaceLocalMulticast() || addr.IsPrivate() {
			return false
		}
		return true
	}
	return false
}

func assertSafeHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("HTTP 节点地址必须为 http(s) URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return errors.New("HTTP 节点地址必须为 http(s) URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return errors.New("HTTP 节点不允许访问本机或内网地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return errors.New("HTTP 节点不允许访问本机或内网地址")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return nil
	}
	for _, ip := range ips {
		if !isPublicIP(ip) {
			return errors.New("HTTP 节点不允许访问本机或内网地址")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// FlowExecutor (PHP app/engine/FlowExecutor.php)
// ---------------------------------------------------------------------------

const maxSteps = 100

// Payload is the JSON shape pushed onto the ai:flow queue.
type Payload struct {
	RunID     int64          `json:"run_id"`
	Resume    *ResumePayload `json:"resume,omitempty"`
	LockRetry int            `json:"lock_retry,omitempty"`
}

// ResumePayload carries confirmation / delay / sandbox resume instructions.
type ResumePayload struct {
	NodeID string `json:"node_id,omitempty"`
	JobID  string `json:"job_id,omitempty"`
	Delay  bool   `json:"delay,omitempty"`
}

// Enqueue pushes one job onto ai:flow, optionally after delay (mirrors
// Webman\RedisQueue\Client::send).
func Enqueue(ctx context.Context, p Payload, delay time.Duration) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if delay > 0 {
		time.AfterFunc(delay, func() {
			_ = support.Store(ctx).RPush(ctx, "ai:flow", string(raw))
		})
		return nil
	}
	return support.Store(ctx).RPush(ctx, "ai:flow", string(raw))
}

// StorePermissions caches the run initiator's permission codes for tool nodes.
func StorePermissions(ctx context.Context, runID int64, perms []string) {
	if perms == nil {
		perms = []string{"*"}
	}
	raw, err := json.Marshal(perms)
	if err != nil {
		return
	}
	_ = support.Store(ctx).Set(ctx, "ai:flow:perm:"+strconv.FormatInt(runID, 10), string(raw), 3600*time.Second)
}

func flowPermissions(ctx context.Context, runID int64) []string {
	raw, ok, err := support.Store(ctx).Get(ctx, "ai:flow:perm:"+strconv.FormatInt(runID, 10))
	if err == nil && ok && raw != "" {
		var perms []string
		if json.Unmarshal([]byte(raw), &perms) == nil {
			return perms
		}
	}
	return []string{"*"}
}

func isCancelled(ctx context.Context, runID int64) bool {
	ok, err := support.Store(ctx).Exists(ctx, "ai:cancel:flow:"+strconv.FormatInt(runID, 10))
	return err == nil && ok
}

var (
	localLockMu sync.Mutex
	localLocks  = map[string]bool{}
)

func acquireLock(ctx context.Context, key, token string) (bool, func()) {
	localLockMu.Lock()
	if localLocks[key] {
		localLockMu.Unlock()
		return false, nil
	}
	localLocks[key] = true
	localLockMu.Unlock()
	_ = support.Store(ctx).Set(ctx, key, token, 900*time.Second)
	return true, func() {
		_ = support.Store(ctx).Del(ctx, key)
		localLockMu.Lock()
		delete(localLocks, key)
		localLockMu.Unlock()
	}
}

// Executor runs one queued/resumed flow run.
type Executor struct{}

// Run executes a flow run by ID. Errors are persisted to ai_flow_run just like
// the PHP engine; the returned error is only for unexpected infrastructure
// failures.
func (Executor) Run(ctx context.Context, runID int64, payload map[string]any) error {
	run, err := db.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
	if err != nil || run.ID == 0 {
		return nil
	}
	if run.Status != "queued" && run.Status != "running" && run.Status != "waiting" {
		return nil
	}
	token := support.RandomHex(8)
	lockKey := "ai:lock:flow:" + strconv.FormatInt(runID, 10)
	locked, release := acquireLock(ctx, lockKey, token)
	if !locked {
		attempt := support.IntOf(payload["lock_retry"])
		if attempt < 3 {
			_ = Enqueue(ctx, Payload{RunID: runID, LockRetry: attempt + 1}, 5*time.Second)
		}
		return nil
	}
	defer release()

	started := time.Now()
	graph, err := ParseGraph(support.StrOf(run.GraphSnapshot))
	if err != nil {
		graph = map[string]any{}
	}
	nodeMap := map[string]map[string]any{}
	order := []string{}
	for _, raw := range support.SliceOf(graph["nodes"]) {
		n, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id := support.StrOf(n["id"])
		if id != "" {
			if _, exists := nodeMap[id]; !exists {
				order = append(order, id)
			}
			nodeMap[id] = n
		}
	}
	edges := support.SliceOf(graph["edges"])
	nextMap := map[string][]map[string]any{}
	for _, raw := range edges {
		e, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		src := support.StrOf(e["source"])
		nextMap[src] = append(nextMap[src], e)
	}

	vars := map[string]any{}
	if saved := support.MapOf(parseJSONObject(support.StrOf(run.OutputJSON))); len(saved) > 0 {
		if savedVars, ok := saved["__vars"].(map[string]any); ok {
			vars = savedVars
		} else {
			vars = parseJSONObject(support.StrOf(run.InputJSON))
		}
	} else {
		vars = parseJSONObject(support.StrOf(run.InputJSON))
	}
	if vars == nil {
		vars = map[string]any{}
	}

	var currentID string
	resume := support.MapOf(payload["resume"])
	ex := executor{ctx: ctx, run: run, runID: runID, started: started, nodeMap: nodeMap}

	if nodeID := support.StrOf(resume["node_id"]); nodeID != "" {
		waitNode := nodeMap[nodeID]
		waitLog := latestWaitingLog(ctx, runID, nodeID)
		if jobID := support.StrOf(resume["job_id"]); jobID != "" {
			job, err := db.Table("ai_sandbox_job").WhereEq("id", jobID).First[models.SandboxJob](ctx)
			if err != nil || job.ID == 0 {
				ex.fail(waitLog, "沙盒作业不存在："+jobID)
				return nil
			}
			outputKey := outputVarKey(support.StrOf(support.MapOf(waitNode["config"])["output_key"]), "tool_output")
			stdout := support.StrOf(job.Stdout)
			summary := strings.TrimSpace(stdout)
			if summary == "" {
				summary = job.ErrorMsg
			}
			vars[outputKey] = truncateRunes(summary, 4000)
			vars[outputKey+"__data"] = map[string]any{
				"job_id":    support.StrOf(job.ID),
				"status":    job.Status,
				"exit_code": support.Int64Of(job.ExitCode),
				"stdout":    truncateRunes(stdout, 8000),
				"stderr":    truncateRunes(support.StrOf(job.Stderr), 2000),
			}
			if waitLog > 0 {
				errMsg := ""
				if job.Status != "success" {
					errMsg = job.ErrorMsg
					if errMsg == "" {
						errMsg = "沙盒执行失败"
					}
					errMsg = truncateRunes(errMsg, 1000)
				}
				values := db.Values{
					"status":      map[bool]string{true: "success", false: "failed"}[job.Status == "success"],
					"output_json": support.JSONString(map[string]any{outputKey: vars[outputKey], "sandbox": vars[outputKey+"__data"]}),
					"error_msg":   errMsg,
					"finished_at": support.NowUnix(),
					"latency_ms":  job.DurationMs,
				}
				_, _ = db.Table("ai_flow_run_log").WhereEq("id", waitLog).Update(ctx, values)
			}
			if job.Status != "success" {
				ex.fail(waitLog, "沙盒执行失败："+job.ErrorMsg)
				return nil
			}
		} else if waitLog > 0 {
			now := support.NowUnix()
			values := db.Values{"status": "success", "finished_at": now}
			row, err := db.Table("ai_flow_run_log").WhereEq("id", waitLog).First[models.FlowRunLog](ctx)
			if err == nil && row.StartedAt != nil {
				values["latency_ms"] = max64(0, (now-*row.StartedAt)) * 1000
			}
			_, _ = db.Table("ai_flow_run_log").WhereEq("id", waitLog).Update(ctx, values)
		}
		_, _ = db.Table("ai_flow_run").WhereEq("id", runID).Update(ctx, db.Values{
			"status": "running", "updated_at": support.NowUnix(),
		})
		next, err := pickNext(nextMap[nodeID], vars, support.StrOf(waitNode["type"]))
		if err != nil {
			ex.fail(0, err.Error())
			return nil
		}
		currentID = support.StrOf(next["target"])
	} else {
		if run.Status == "queued" {
			startedAt := run.StartedAt
			if startedAt == nil {
				now := support.NowUnix()
				startedAt = &now
			}
			_, _ = db.Table("ai_flow_run").WhereEq("id", runID).Update(ctx, db.Values{
				"status": "running", "started_at": *startedAt, "updated_at": support.NowUnix(),
			})
		}
		for _, id := range order {
			if support.StrOf(nodeMap[id]["type"]) == "start" {
				currentID = id
				break
			}
		}
		if currentID == "" {
			ex.fail(0, "流程缺少开始节点")
			return nil
		}
	}

	seq, _ := db.Table("ai_flow_run_log").WhereEq("run_id", runID).Max[int](ctx, "seq")
	guard := 0
	var currentLog int64
	for {
		if isCancelled(ctx, runID) {
			ex.markCancelled()
			return nil
		}
		if currentID == "" {
			ex.fail(currentLog, "流程在到达结束节点前中断（无后续连线）")
			return nil
		}
		node, ok := nodeMap[currentID]
		if !ok {
			ex.fail(currentLog, "节点不存在："+currentID)
			return nil
		}
		if guard >= maxSteps {
			ex.fail(currentLog, "流程执行超过最大步数限制（"+strconv.Itoa(maxSteps)+"）")
			return nil
		}
		guard++
		nodeType := support.StrOf(node["type"])
		cfg := support.MapOf(node["config"])
		nodeName := support.StrOf(node["name"])
		if nodeName == "" {
			nodeName = nodeType
		}
		seq++
		logStart := time.Now()
		now := support.NowUnix()
		logID := snowflake.Next()
		err := db.Table("ai_flow_run_log").Insert(ctx, db.Values{
			"id":         logID,
			"tenant_id":  run.TenantID,
			"run_id":     runID,
			"node_id":    currentID,
			"node_type":  nodeType,
			"node_name":  truncateRunes(nodeName, 128),
			"seq":        seq,
			"status":     "running",
			"input_json": support.JSONString(vars),
			"started_at": now,
			"created_at": now,
		})
		if err != nil {
			return err
		}
		currentLog = logID

		finishLog := func(status, outputJSON, errMsg string, tokens int) {
			end := support.NowUnix()
			values := db.Values{
				"status":      status,
				"output_json": outputJSON,
				"error_msg":   errMsg,
				"tokens":      tokens,
				"finished_at": end,
				"latency_ms":  time.Since(logStart).Milliseconds(),
			}
			_, _ = db.Table("ai_flow_run_log").WhereEq("id", logID).Update(ctx, values)
		}

		switch nodeType {
		case "end":
			output := map[string]any{}
			for _, raw := range support.SliceOf(cfg["outputs"]) {
				key := support.StrOf(raw)
				v, exists := vars[key]
				if !exists {
					v = ""
				}
				output[key] = v
			}
			finishLog("success", support.JSONString(output), "", 0)
			currentLog = 0
			fresh, err := db.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
			if err != nil || fresh.Status == "cancelled" {
				return nil
			}
			_, _ = db.Table("ai_flow_run").WhereEq("id", runID).Update(ctx, db.Values{
				"status":      "success",
				"output_json": support.JSONString(output),
				"finished_at": support.NowUnix(),
				"duration_ms": fresh.DurationMs + time.Since(started).Milliseconds(),
				"updated_at":  support.NowUnix(),
			})
			notify(ctx, fresh, "success")
			return nil

		case "confirm":
			waitOutput := map[string]any{
				"wait_type": "confirm",
				"title":     valueOr(support.StrOf(cfg["title"]), "确认"),
				"content":   interpolate(support.StrOf(cfg["content"]), vars),
			}
			_, _ = db.Table("ai_flow_run_log").WhereEq("id", logID).Update(ctx, db.Values{
				"status": "waiting", "output_json": support.JSONString(waitOutput),
			})
			currentLog = 0
			if ex.pauseRun(vars) {
				notify(ctx, ex.currentRun(), "waiting")
			}
			return nil

		case "llm":
			agentID := support.Int64Of(cfg["agent_id"])
			var agentModelID int64
			system := "你是AI助手 编排助手，请严格按提示完成任务。"
			if agentID > 0 {
				if agent, err := db.Table("ai_agent").WhereEq("id", agentID).First[models.Agent](ctx); err == nil && agent.ID > 0 {
					agentModelID = agent.ModelID
					if strings.TrimSpace(agent.SystemPrompt) != "" {
						system += "\n\n【专家设定】\n" + agent.SystemPrompt
					}
				}
			}
			model, err := llmResolve(ctx, "flow_llm", agentModelID, support.Int64Of(cfg["model_id"]))
			if err != nil {
				ex.fail(logID, err.Error())
				return nil
			}
			prompt := interpolate(support.StrOf(cfg["prompt"]), vars)
			res, err := llmChat(ctx, model, system, prompt)
			if err != nil {
				ex.fail(logID, err.Error())
				return nil
			}
			outputKey := outputVarKey(support.StrOf(cfg["output_key"]), "llm_output")
			vars[outputKey] = res.Content
			llmLogUsage(ctx, map[string]any{"tenant_id": run.TenantID, "flow_run_id": runID, "user_type": "system"}, model, res, "flow_llm", "system")
			finishLog("success", support.JSONString(map[string]any{outputKey: res.Content}), "", res.PromptTokens+res.CompletionTokens)
			currentLog = 0

		case "knowledge":
			outputKey := outputVarKey(support.StrOf(cfg["output_key"]), "knowledge")
			query := interpolate(support.StrOf(cfg["query"]), vars)
			kbIDs := []int64{}
			for _, raw := range support.SliceOf(cfg["kb_ids"]) {
				if id := support.Int64Of(raw); id > 0 {
					kbIDs = append(kbIDs, id)
				}
			}
			topK := minInt(10, maxInt(1, support.IntOf(cfg["top_k"])))
			items := searchKnowledge(ctx, kbIDs, query, topK)
			if len(items) == 0 {
				vars[outputKey] = "（未检索到相关资料）"
			} else {
				parts := make([]string, 0, len(items))
				for i, item := range items {
					parts = append(parts, "【资料"+strconv.Itoa(i+1)+"】"+support.StrOf(item["content"]))
				}
				vars[outputKey] = strings.Join(parts, "\n\n")
			}
			vars[outputKey+"__refs"] = items
			finishLog("success", support.JSONString(map[string]any{outputKey: vars[outputKey], "__refs": items}), "", 0)
			currentLog = 0

		case "tool":
			toolCode := support.StrOf(cfg["tool_code"])
			if toolCode == "" {
				ex.fail(logID, "工具节点未选择工具")
				return nil
			}
			args := map[string]any{}
			switch raw := cfg["args"].(type) {
			case string:
				decoded := parseJSONObject(interpolate(raw, vars))
				args = decoded
			case map[string]any:
				args = raw
			}
			outputKey := outputVarKey(support.StrOf(cfg["output_key"]), "tool_output")
			res, err := executeTool(ctx, toolCode, args, run, currentID, flowPermissions(ctx, runID))
			if err != nil {
				finishLog("failed", support.JSONString(map[string]any{outputKey: "", "error": err.Error()}), truncateRunes(err.Error(), 1000), 0)
				ex.fail(logID, "工具「"+toolCode+"」执行失败："+err.Error())
				return nil
			}
			vars[outputKey] = truncateRunes(res.Summary, 4000)
			vars[outputKey+"__data"] = res.Data
			finishLog("success", support.JSONString(map[string]any{outputKey: vars[outputKey]}), "", 0)
			currentLog = 0

		case "http":
			method := strings.ToUpper(support.StrOf(cfg["method"]))
			if method == "" {
				method = http.MethodGet
			}
			if !inStrings(method, []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"}) {
				method = http.MethodGet
			}
			rawURL := strings.TrimSpace(interpolate(support.StrOf(cfg["url"]), vars))
			if err := assertSafeHTTPURL(rawURL); err != nil {
				ex.fail(logID, err.Error())
				return nil
			}
			headers := map[string]string{}
			switch raw := cfg["headers"].(type) {
			case string:
				for k, v := range parseJSONObject(interpolate(raw, vars)) {
					headers[strings.TrimSpace(k)] = interpolate(support.StrOf(v), vars)
				}
			case map[string]any:
				for k, v := range raw {
					headers[strings.TrimSpace(k)] = interpolate(support.StrOf(v), vars)
				}
			}
			timeout := minInt(60, maxInt(1, support.IntOf(cfg["timeout"])))
			client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
			var bodyReader io.Reader
			isJSON := false
			if method != http.MethodGet && method != http.MethodHead {
				switch raw := cfg["body"].(type) {
				case map[string]any, []any:
					encoded := support.JSONString(raw)
					bodyReader = strings.NewReader(encoded)
					isJSON = true
				case string:
					text := strings.TrimSpace(interpolate(raw, vars))
					if text != "" {
						decoded := parseJSONObject(text)
						if decoded != nil {
							bodyReader = strings.NewReader(text)
							isJSON = true
						} else {
							bodyReader = strings.NewReader(text)
						}
					}
				}
			}
			req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
			if err != nil {
				ex.fail(logID, err.Error())
				return nil
			}
			for k, v := range headers {
				if k != "" {
					req.Header.Set(k, v)
				}
			}
			if isJSON && req.Header.Get("Content-Type") == "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := client.Do(req)
			if err != nil {
				ex.fail(logID, err.Error())
				return nil
			}
			respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 20_000))
			_ = resp.Body.Close()
			statusCode := resp.StatusCode
			bodyText := truncateRunes(string(respBody), 20_000)
			outputKey := outputVarKey(support.StrOf(cfg["output_key"]), "http_output")
			vars[outputKey] = bodyText
			vars[outputKey+"__status"] = statusCode
			finishLog("success", support.JSONString(map[string]any{outputKey: bodyText, "status": statusCode}), "", 0)
			currentLog = 0

		case "delay":
			seconds := minInt(60, maxInt(0, support.IntOf(cfg["seconds"])))
			if seconds > 3 {
				_, _ = db.Table("ai_flow_run_log").WhereEq("id", logID).Update(ctx, db.Values{
					"status": "waiting",
					"output_json": support.JSONString(map[string]any{
						"wait_type": "delay", "seconds": seconds,
					}),
				})
				currentLog = 0
				if ex.pauseRun(vars) {
					notify(ctx, ex.currentRun(), "waiting")
					_ = Enqueue(ctx, Payload{
						RunID:  runID,
						Resume: &ResumePayload{NodeID: currentID, Delay: true},
					}, time.Duration(seconds)*time.Second)
				}
				return nil
			}
			if seconds > 0 {
				select {
				case <-time.After(time.Duration(seconds) * time.Second):
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			finishLog("success", support.JSONString(map[string]any{"slept_seconds": seconds}), "", 0)
			currentLog = 0

		case "set":
			key := outputVarKey(support.StrOf(cfg["variable"]), "")
			if key == "" {
				ex.fail(logID, "变量赋值节点缺少变量名")
				return nil
			}
			value := interpolate(support.StrOf(cfg["value"]), vars)
			vars[key] = value
			finishLog("success", support.JSONString(map[string]any{key: value}), "", 0)
			currentLog = 0

		case "template":
			outputKey := outputVarKey(support.StrOf(cfg["output_key"]), "template_output")
			rendered := interpolate(support.StrOf(cfg["template"]), vars)
			vars[outputKey] = rendered
			finishLog("success", support.JSONString(map[string]any{outputKey: rendered}), "", 0)
			currentLog = 0

		case "condition":
			delete(vars, "__condition_result")
			left := interpolate(support.StrOf(cfg["left"]), vars)
			right := interpolate(support.StrOf(cfg["right"]), vars)
			op := support.StrOf(cfg["operator"])
			if op == "" {
				op = "eq"
			}
			ok := false
			switch op {
			case "eq":
				ok = left == right
			case "neq":
				ok = left != right
			case "contains":
				ok = strings.Contains(left, right)
			case "not_contains":
				ok = !strings.Contains(left, right)
			case "gt":
				lf, e1 := strconv.ParseFloat(left, 64)
				rf, e2 := strconv.ParseFloat(right, 64)
				ok = e1 == nil && e2 == nil && lf > rf
			case "lt":
				lf, e1 := strconv.ParseFloat(left, 64)
				rf, e2 := strconv.ParseFloat(right, 64)
				ok = e1 == nil && e2 == nil && lf < rf
			case "empty":
				ok = left == ""
			case "not_empty":
				ok = left != ""
			}
			vars["__condition_result"] = ok
			finishLog("success", support.JSONString(map[string]any{"result": ok}), "", 0)
			currentLog = 0

		case "loop":
			// Extension node for bounded iteration (PHP has no dedicated loop
			// node; cycles are rejected by the validator). config.items may be
			// interpolated to a list or comma-separated string, or config.count
			// repeats config.template up to max_iterations.
			outputKey := outputVarKey(support.StrOf(cfg["output_key"]), "loop_output")
			limit := minInt(100, maxInt(1, support.IntOf(cfg["max_iterations"])))
			items := []any{}
			switch raw := cfg["items"].(type) {
			case []any:
				items = raw
			case string:
				decoded := parseJSONArray(interpolate(raw, vars))
				if len(decoded) > 0 {
					items = decoded
				} else if trimmed := strings.TrimSpace(interpolate(raw, vars)); trimmed != "" {
					for _, piece := range strings.Split(trimmed, ",") {
						items = append(items, strings.TrimSpace(piece))
					}
				}
			}
			if len(items) == 0 {
				count := minInt(limit, maxInt(0, support.IntOf(cfg["count"])))
				for i := 0; i < count; i++ {
					items = append(items, i+1)
				}
			}
			if len(items) > limit {
				items = items[:limit]
			}
			results := make([]string, 0, len(items))
			for i, item := range items {
				vars["__loop_index"] = i + 1
				vars["__loop_item"] = item
				if tpl := support.StrOf(cfg["template"]); tpl != "" {
					results = append(results, interpolate(tpl, vars))
				} else {
					results = append(results, support.StrOf(item))
				}
			}
			delete(vars, "__loop_index")
			delete(vars, "__loop_item")
			vars[outputKey] = strings.Join(results, "\n")
			vars[outputKey+"__items"] = results
			finishLog("success", support.JSONString(map[string]any{outputKey: vars[outputKey], "__items": results}), "", 0)
			currentLog = 0

		case "start":
			for _, raw := range support.SliceOf(cfg["inputs"]) {
				in := support.MapOf(raw)
				key := support.StrOf(in["key"])
				if key == "" {
					continue
				}
				if val, exists := vars[key]; !exists || val == "" || val == nil {
					vars[key] = interpolate(support.StrOf(in["default"]), vars)
				}
			}

		default:
			// Unknown non-terminal node: no-op, consistent with PHP.
		}

		if currentLog != 0 {
			finishLog("success", "", "", 0)
			currentLog = 0
		}
		next, err := pickNext(nextMap[currentID], vars, nodeType)
		if err != nil {
			ex.fail(0, err.Error())
			return nil
		}
		delete(vars, "__condition_result")
		currentID = support.StrOf(next["target"])
	}
}

type executor struct {
	ctx     context.Context
	run     models.FlowRun
	runID   int64
	started time.Time
	nodeMap map[string]map[string]any
}

func (e *executor) currentRun() models.FlowRun {
	fresh, err := db.Table("ai_flow_run").WhereEq("id", e.runID).First[models.FlowRun](e.ctx)
	if err == nil && fresh.ID > 0 {
		return fresh
	}
	return e.run
}

func (e *executor) pauseRun(vars map[string]any) bool {
	fresh := e.currentRun()
	if fresh.Status == "cancelled" {
		return false
	}
	_, _ = db.Table("ai_flow_run").WhereEq("id", e.runID).Update(e.ctx, db.Values{
		"status":      "waiting",
		"output_json": support.JSONString(map[string]any{"__vars": vars}),
		"duration_ms": fresh.DurationMs + time.Since(e.started).Milliseconds(),
		"updated_at":  support.NowUnix(),
	})
	return true
}

func (e *executor) markCancelled() {
	fresh := e.currentRun()
	if inStrings(fresh.Status, []string{"success", "failed", "cancelled"}) {
		return
	}
	_, _ = db.Table("ai_flow_run").WhereEq("id", e.runID).Update(e.ctx, db.Values{
		"status":      "cancelled",
		"error_msg":   "用户取消",
		"finished_at": support.NowUnix(),
		"duration_ms": fresh.DurationMs + time.Since(e.started).Milliseconds(),
		"updated_at":  support.NowUnix(),
	})
	notify(e.ctx, fresh, "cancelled")
}

func (e *executor) fail(logID int64, msg string) {
	msg = truncateRunes(msg, 500)
	if logID > 0 {
		_, _ = db.Table("ai_flow_run_log").WhereEq("id", logID).Update(e.ctx, db.Values{
			"status": "failed", "error_msg": truncateRunes(msg, 1000),
			"finished_at": support.NowUnix(),
		})
	}
	fresh := e.currentRun()
	if inStrings(fresh.Status, []string{"success", "failed", "cancelled"}) {
		return
	}
	_, _ = db.Table("ai_flow_run").WhereEq("id", e.runID).Update(e.ctx, db.Values{
		"status":      "failed",
		"error_msg":   msg,
		"finished_at": support.NowUnix(),
		"duration_ms": fresh.DurationMs + time.Since(e.started).Milliseconds(),
		"updated_at":  support.NowUnix(),
	})
	notify(e.ctx, fresh, "failed")
}

func notify(ctx context.Context, run models.FlowRun, status string) {
	if run.UserType != "admin" || run.UserID <= 0 {
		return
	}
	_, _ = realtime.Publish(ctx, "admin:admin:"+strconv.FormatInt(run.UserID, 10), map[string]any{
		"e": "notify",
		"d": map[string]any{
			"type":    "flow_status",
			"run_id":  support.StrOf(run.ID),
			"flow_id": support.StrOf(run.FlowID),
			"status":  status,
		},
	}, "")
}

func latestWaitingLog(ctx context.Context, runID int64, nodeID string) int64 {
	row, err := db.Table("ai_flow_run_log").
		WhereEq("run_id", runID).WhereEq("node_id", nodeID).WhereEq("status", "waiting").
		OrderByDesc("seq").First[models.FlowRunLog](ctx)
	if err != nil {
		return 0
	}
	return row.ID
}

func pickNext(edges []map[string]any, vars map[string]any, sourceType string) (map[string]any, error) {
	if len(edges) == 0 {
		return nil, nil
	}
	if sourceType == "condition" {
		want := "false"
		if support.BoolOf(vars["__condition_result"]) {
			want = "true"
		}
		for _, e := range edges {
			if support.StrOf(e["sourceHandle"]) == want {
				return e, nil
			}
		}
		return nil, fmt.Errorf("条件分支缺少 %s 分支连线", want)
	}
	for _, e := range edges {
		handle := e["sourceHandle"]
		if handle == nil || handle == "" {
			return e, nil
		}
	}
	return edges[0], nil
}

func outputVarKey(key, fallback string) string {
	clean := strings.TrimLeft(unsafeVarKeyRe.ReplaceAllString(key, ""), "_")
	if clean != "" {
		return clean
	}
	return fallback
}

func interpolate(text string, vars map[string]any) string {
	return variableRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := variableRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		v := vars[sub[1]]
		if v == nil {
			return ""
		}
		switch typed := v.(type) {
		case string:
			return typed
		case float64:
			return strconv.FormatFloat(typed, 'f', -1, 64)
		case int64:
			return strconv.FormatInt(typed, 10)
		case int:
			return strconv.Itoa(typed)
		case bool:
			return strconv.FormatBool(typed)
		default:
			return support.JSONString(v)
		}
	})
}

// ---------------------------------------------------------------------------
// TriggerByCode (PHP app/service/FlowTriggerService.php)
// ---------------------------------------------------------------------------

// TriggerActor carries actor information for API-triggered flows.
type TriggerActor struct {
	UserType    string
	UserID      int64
	TenantID    int64
	Permissions []string
}

// TriggerByCode starts an enabled flow by its code and returns the run ID.
func TriggerByCode(ctx context.Context, code string, payload map[string]any, actor TriggerActor) (int64, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return 0, errors.New("ai_flow_code_required")
	}
	flow, err := db.Table("ai_flow").WhereEq("code", code).WhereEq("status", "enabled").
		WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || flow.ID == 0 {
		return 0, errors.New("ai_flow_not_enabled")
	}
	tenantID := actor.TenantID
	if tenantID == 0 {
		tenantID = flow.TenantID
	}
	userType := actor.UserType
	if userType == "" {
		userType = "system"
	}
	runID := snowflake.Next()
	now := support.NowUnix()
	err = db.Table("ai_flow_run").Insert(ctx, db.Values{
		"id":             runID,
		"tenant_id":      tenantID,
		"flow_id":        flow.ID,
		"flow_version":   flow.Version,
		"trigger_id":     0,
		"trigger_type":   "api",
		"status":         "queued",
		"graph_snapshot": flow.GraphJSON,
		"input_json":     support.JSONString(payload),
		"user_type":      userType,
		"user_id":        actor.UserID,
		"created_at":     now,
		"updated_at":     now,
	})
	if err != nil {
		return 0, err
	}
	perms := actor.Permissions
	if len(perms) == 0 {
		perms = []string{"*"}
	}
	StorePermissions(ctx, runID, perms)
	if err := Enqueue(ctx, Payload{RunID: runID}, 0); err != nil {
		return 0, err
	}
	return runID, nil
}

// ---------------------------------------------------------------------------
// Local model / knowledge / tool adapters used by the executor
// ---------------------------------------------------------------------------

var llmResolve = defaultResolve
var llmChat = defaultChat
var llmLogUsage = defaultLogUsage

func defaultResolve(ctx context.Context, scene string, agentModelID, requestModelID int64) (llmModelContext, error) {
	mc, err := llm.Resolve(ctx, scene, agentModelID, requestModelID, nil, false)
	return llmModelContext(mc), err
}

func defaultChat(ctx context.Context, m llmModelContext, system, prompt string) (llmCallResult, error) {
	res, err := (llm.Client{}).Chat(ctx, llm.ModelContext(m), system, []llm.Message{{Role: "user", Content: prompt}}, nil, llm.Options{})
	return llmCallResult(res), err
}

func defaultLogUsage(ctx context.Context, meta map[string]any, m llmModelContext, res llmCallResult, scene, channel string) {
	llm.LogUsage(ctx, meta, llm.ModelContext(m), llm.CallResult(res), scene, channel, "success", "")
}

type llmModelContext = llm.ModelContext
type llmCallResult = llm.CallResult

// searchKnowledge ports the keyword half of PHP KnowledgeSearcher::search.
func searchKnowledge(ctx context.Context, kbIDs []int64, query string, topK int) []map[string]any {
	query = strings.TrimSpace(query)
	if query == "" {
		return []map[string]any{}
	}
	q := db.Table("ai_knowledge_chunk").Limit(3000)
	if len(kbIDs) > 0 {
		q = q.WhereIn("kb_id", kbIDs)
	}
	rows, err := q.Get[models.KnowledgeChunk](ctx)
	if err != nil || len(rows) == 0 {
		return []map[string]any{}
	}
	terms := tokenize(query)
	total := math.Max(1, float64(len(rows)))
	type scored struct {
		chunk models.KnowledgeChunk
		score float64
	}
	var ranked []scored
	maxScore := 0.0
	for _, chunk := range rows {
		content := strings.ToLower(chunk.Content)
		score := 0.0
		for term, tf := range terms {
			cnt := strings.Count(content, term)
			if cnt > 0 {
				score += math.Min(5, float64(cnt)) * math.Log(1+total/(1+float64(tf)))
			}
		}
		if score > 0 {
			ranked = append(ranked, scored{chunk: chunk, score: score})
			if score > maxScore {
				maxScore = score
			}
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	items := []map[string]any{}
	for _, row := range ranked {
		if maxScore > 0 && row.score < maxScore*0.15 {
			continue
		}
		if len(items) >= topK {
			break
		}
		title := ""
		if row.chunk.DocID > 0 {
			if doc, err := db.Table("ai_knowledge_doc").WhereEq("id", row.chunk.DocID).First[models.KnowledgeDoc](ctx); err == nil {
				title = doc.Title
			}
		}
		items = append(items, map[string]any{
			"chunk_id":  support.StrOf(row.chunk.ID),
			"doc_id":    support.StrOf(row.chunk.DocID),
			"doc_title": title,
			"kb_id":     support.StrOf(row.chunk.KBID),
			"seq":       row.chunk.Seq,
			"content":   row.chunk.Content,
			"score":     math.Round(row.score*10000) / 10000,
		})
	}
	return items
}

var asciiWordRe = regexp.MustCompile(`[a-z0-9_]+`)

func tokenize(query string) map[string]int {
	terms := map[string]int{}
	q := strings.ToLower(query)
	for _, word := range asciiWordRe.FindAllString(q, -1) {
		if utf8.RuneCountInString(word) >= 2 {
			terms[word]++
		}
	}
	var han []rune
	for _, r := range q {
		if unicodeHan(r) {
			han = append(han, r)
		}
	}
	for i := 0; i+1 < len(han); i++ {
		terms[string(han[i:i+2])]++
	}
	if len(terms) == 0 {
		terms[q] = 1
	}
	return terms
}

func unicodeHan(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x20000 && r <= 0x2A6DF) || (r >= 0xF900 && r <= 0xFAFF)
}

type toolResult struct {
	Summary string
	Data    map[string]any
}

// executeTool executes the built-in tools supported by the Go port and MCP
// tools declared by the plugin; other built-ins are reported as unavailable.
func executeTool(ctx context.Context, code string, args map[string]any, run models.FlowRun,
	nodeID string, permissions []string) (toolResult, error) {
	row, err := db.Table("ai_tool").WhereEq("code", code).WhereEq("status", 1).
		WhereNull("deleted_at").First[models.Tool](ctx)
	if err != nil || row.ID == 0 {
		return toolResult{}, errors.New("工具不存在：" + code)
	}
	switch code {
	case "get_current_time":
		return toolResult{Summary: time.Now().Format("2006-01-02 15:04:05"), Data: map[string]any{}}, nil
	case "knowledge_search":
		q := support.StrOf(args["query"])
		kbIDs := support.ToInt64Slice(args["kb_ids"])
		topK := minInt(10, maxInt(1, support.IntOf(args["top_k"])))
		items := searchKnowledge(ctx, kbIDs, q, topK)
		if len(items) == 0 {
			return toolResult{Summary: "（未检索到相关资料）", Data: map[string]any{"items": items}}, nil
		}
		parts := make([]string, 0, len(items))
		for i, item := range items {
			parts = append(parts, "【资料"+strconv.Itoa(i+1)+"】"+support.StrOf(item["content"]))
		}
		return toolResult{Summary: strings.Join(parts, "\n\n"), Data: map[string]any{"items": items}}, nil
	}
	if row.Source == "mcp" {
		connectors, err := db.Table("ai_mcp_connector").WhereEq("status", 1).
			WhereNull("deleted_at").Get[models.MCPConnector](ctx)
		if err == nil {
			for _, conn := range connectors {
				var tools []any
				if support.ParseJSON(support.StrOf(conn.ToolsJSON), &tools) == nil {
					for _, raw := range tools {
						entry := support.MapOf(raw)
						name := support.StrOf(entry["name"])
						if name != code && name != row.Name {
							continue
						}
						headers := map[string]string{}
						_ = support.ParseJSON(support.StrOf(conn.HeadersJSON), &headers)
						client := support.NewMCPClient(conn.URL, headers, 15*time.Second)
						res := client.Call(ctx, name, args)
						if res.Status != "success" {
							return toolResult{}, errors.New(res.Error)
						}
						return toolResult{Summary: res.Summary, Data: map[string]any{}}, nil
					}
				}
			}
		}
	}
	_ = run
	_ = nodeID
	_ = permissions
	return toolResult{}, errors.New("工具执行器暂不可用")
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func parseJSONObject(raw string) map[string]any {
	var out map[string]any
	if json.Unmarshal([]byte(raw), &out) != nil {
		return map[string]any{}
	}
	if out == nil {
		return map[string]any{}
	}
	return out
}

func parseJSONArray(raw string) []any {
	var out []any
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil
	}
	return out
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func inStrings(v string, list []string) bool {
	for _, item := range list {
		if v == item {
			return true
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
