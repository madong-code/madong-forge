package ops

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/redis"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// MonitorConfigItem is a single entry in the static environment or dynamic
// runtime configuration lists shared by the PHP and Go backends.
type MonitorConfigItem struct {
	Name  string   `json:"name"`
	Value string   `json:"value"`
	Tags  []string `json:"tags,omitempty"`
}

var processStart = time.Now()

// ServerMonitor assembles the {cpu,memory,disk,environment,dynamic} monitor
// payload. Unavailable metrics degrade to zero rather than failing the endpoint.
func ServerMonitor(ctx context.Context) map[string]any {
	return map[string]any{
		"cpu":         cpuInfo(ctx),
		"memory":      memoryInfo(ctx),
		"disk":        diskInfo(ctx),
		"environment": environmentConfig(),
		"dynamic":     dynamicConfig(),
	}
}

func cpuInfo(ctx context.Context) map[string]any {
	out := map[string]any{
		"cpu_name":             "未知",
		"physical_cores":       strconv.Itoa(runtime.NumCPU()),
		"logical_cores":        strconv.Itoa(runtime.NumCPU()),
		"cache_size_mb":        float64(0),
		"cpu_usage_percentage": float64(0),
		"free_cpu_percentage":  float64(100),
	}

	if runtime.GOOS == "windows" {
		raw, err := fixedPowerShell(ctx, `Get-CimInstance Win32_Processor | Select-Object Name, LoadPercentage, NumberOfCores, NumberOfLogicalProcessors, L2CacheSize, L3CacheSize | ConvertTo-Json`)
		if err == nil {
			var processors []map[string]any
			if err := json.Unmarshal([]byte(raw), &processors); err != nil {
				var single map[string]any
				if json.Unmarshal([]byte(raw), &single) == nil {
					processors = []map[string]any{single}
				}
			}

			var name string
			var cores, logical, cacheKB int64
			var usage float64
			for _, p := range processors {
				if name == "" {
					name = asString(p["Name"])
				}
				usage += asFloat(p["LoadPercentage"])
				cores += int64(asFloat(p["NumberOfCores"]))
				logical += int64(asFloat(p["NumberOfLogicalProcessors"]))
				cache := int64(asFloat(p["L3CacheSize"]))
				if cache == 0 {
					cache = int64(asFloat(p["L2CacheSize"]))
				}
				if cacheKB == 0 {
					cacheKB = cache
				}
			}
			if len(processors) > 0 {
				if name != "" {
					out["cpu_name"] = name
				}
				if cores > 0 {
					out["physical_cores"] = strconv.FormatInt(cores, 10)
				}
				if logical > 0 {
					out["logical_cores"] = strconv.FormatInt(logical, 10)
				}
				usage = usage / float64(len(processors))
				out["cpu_usage_percentage"] = round2(usage)
				out["free_cpu_percentage"] = round2(100 - usage)
				out["cache_size_mb"] = round2(float64(cacheKB) / 1024)
			}
		}

		return out
	}

	if name := readProcLine("/proc/cpuinfo", "model name"); name != "" {
		out["cpu_name"] = name
	}
	if sockets := countProcLines("/proc/cpuinfo", "physical id"); sockets > 0 {
		out["physical_cores"] = strconv.Itoa(sockets)
	}
	if processors := countProcLines("/proc/cpuinfo", "processor"); processors > 0 {
		out["logical_cores"] = strconv.Itoa(processors)
	}
	if cache := readProcLine("/proc/cpuinfo", "cache size"); cache != "" {
		if kb, err := strconv.ParseInt(strings.Fields(cache)[0], 10, 64); err == nil {
			out["cache_size_mb"] = round2(float64(kb) / 1024)
		}
	}

	start, err1 := readCPUStat()
	time.Sleep(150 * time.Millisecond)
	end, err2 := readCPUStat()
	if err1 == nil && err2 == nil && end.total > start.total {
		usage := float64(end.active-start.active) / float64(end.total-start.total) * 100
		out["cpu_usage_percentage"] = round2(usage)
		out["free_cpu_percentage"] = round2(100 - usage)
	}

	return out
}

type cpuStat struct{ total, active int64 }

func readCPUStat() (cpuStat, error) {
	file, err := os.Open("/proc/stat")
	if err != nil {
		return cpuStat{}, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		var stat cpuStat
		for i, field := range fields[1:] {
			value, err := strconv.ParseInt(field, 10, 64)
			if err != nil {
				continue
			}
			stat.total += value
			if i != 3 { // iowait is idle time
				stat.active += value
			}
		}
		return stat, nil
	}

	return cpuStat{}, scanner.Err()
}

func memoryInfo(ctx context.Context) map[string]any {
	out := map[string]any{
		"total_memory":         float64(0),
		"available_memory":     float64(0),
		"used_memory":          float64(0),
		"process_memory_usage": float64(0),
		"memory_usage_rate":    "0.00",
	}

	var totalGB, availableGB, usedGB float64
	if runtime.GOOS == "windows" {
		raw, err := fixedPowerShell(ctx, `Get-CimInstance Win32_OperatingSystem | Select-Object TotalVisibleMemorySize, FreePhysicalMemory | ConvertTo-Json`)
		if err == nil {
			var stat map[string]any
			if json.Unmarshal([]byte(raw), &stat) == nil {
				totalKB := asFloat(stat["TotalVisibleMemorySize"])
				freeKB := asFloat(stat["FreePhysicalMemory"])
				totalGB = totalKB / 1024 / 1024
				availableGB = freeKB / 1024 / 1024
				usedGB = totalGB - availableGB
			}
		}
	} else {
		totalKB := asFloat(parseMemKB(readProcLine("/proc/meminfo", "MemTotal:")))
		availableKB := asFloat(parseMemKB(readProcLine("/proc/meminfo", "MemAvailable:")))
		if availableKB == 0 {
			freeKB := asFloat(parseMemKB(readProcLine("/proc/meminfo", "MemFree:")))
			availableKB = freeKB
		}
		totalGB = totalKB / 1024 / 1024
		availableGB = availableKB / 1024 / 1024
		usedGB = totalGB - availableGB
	}

	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	out["total_memory"] = round2(totalGB)
	out["available_memory"] = round2(availableGB)
	out["used_memory"] = round2(usedGB)
	out["process_memory_usage"] = round2(float64(stats.Sys) / 1024 / 1024)
	if totalGB > 0 {
		out["memory_usage_rate"] = fmt.Sprintf("%.2f", usedGB/totalGB*100)
	}

	return out
}

func diskInfo(ctx context.Context) []map[string]any {
	disks := make([]map[string]any, 0)

	if runtime.GOOS == "windows" {
		raw, err := fixedPowerShell(ctx, `Get-CimInstance Win32_LogicalDisk -Filter "DriveType=3" | Select-Object DeviceID, Size, FreeSpace | ConvertTo-Json`)
		if err != nil {
			return disks
		}

		var drives []map[string]any
		if err := json.Unmarshal([]byte(raw), &drives); err != nil {
			var single map[string]any
			if json.Unmarshal([]byte(raw), &single) == nil {
				drives = []map[string]any{single}
			}
		}

		for _, drive := range drives {
			total := asFloat(drive["Size"])
			free := asFloat(drive["FreeSpace"])
			if total <= 0 {
				continue
			}
			used := total - free
			name := asString(drive["DeviceID"])
			disks = append(disks, map[string]any{
				"filesystem":     name,
				"size":           formatBytes(int64(total), 2),
				"available":      formatBytes(int64(free), 2),
				"used":           formatBytes(int64(used), 2),
				"use_percentage": fmt.Sprintf("%.2f%%", used/total*100),
				"mounted_on":     name,
			})
		}

		return disks
	}

	raw, err := fixedCommand(ctx, "df", "-h")
	if err != nil {
		return disks
	}
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || !strings.HasPrefix(fields[0], "/dev/") {
			continue
		}
		disks = append(disks, map[string]any{
			"filesystem":     fields[0],
			"size":           fields[1],
			"used":           fields[2],
			"available":      fields[3],
			"use_percentage": fields[4],
			"mounted_on":     fields[5],
		})
	}

	return disks
}

// environmentConfig returns static runtime and environment settings.
func environmentConfig() []MonitorConfigItem {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "production"
	}
	gc := os.Getenv("GOGC")
	if gc == "" {
		gc = "100"
	}

	items := []MonitorConfigItem{
		{Name: "运行环境", Value: "Go"},
		{Name: "Go版本", Value: runtime.Version()},
		{Name: "操作系统", Value: runtime.GOOS + "/" + runtime.GOARCH},
		{Name: "项目路径", Value: cwd},
		{Name: "应用环境", Value: appEnv},
		{Name: "GOMAXPROCS", Value: strconv.Itoa(runtime.GOMAXPROCS(0))},
		{Name: "GOGC", Value: gc},
		{Name: "GOROOT", Value: runtime.GOROOT()},
	}

	if buildVersion := buildRevision(); buildVersion != "" {
		items = append(items, MonitorConfigItem{Name: "构建版本", Value: buildVersion})
	}

	return items
}

func buildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && setting.Value != "" {
			return setting.Value
		}
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return ""
}

// dynamicConfig returns runtime state that changes while the process is alive.
func dynamicConfig() []MonitorConfigItem {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	return []MonitorConfigItem{
		{Name: "进程ID", Value: strconv.Itoa(os.Getpid())},
		{Name: "运行时长", Value: formatUptime(time.Since(processStart))},
		{Name: "Goroutines", Value: strconv.Itoa(runtime.NumGoroutine())},
		{Name: "进程内存占用", Value: formatBytes(int64(stats.Sys), 2)},
		{Name: "堆分配内存", Value: formatBytes(int64(stats.HeapAlloc), 2)},
		{Name: "堆系统内存", Value: formatBytes(int64(stats.HeapSys), 2)},
		{Name: "GC次数", Value: strconv.FormatUint(uint64(stats.NumGC), 10)},
		{Name: "GC累计暂停", Value: time.Duration(stats.PauseTotalNs).String()},
	}
}

func formatUptime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	days := total / 86400
	hours := (total % 86400) / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60

	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d天", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d小时", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%d分", minutes))
	}
	parts = append(parts, fmt.Sprintf("%d秒", seconds))
	return strings.Join(parts, "")
}

func fixedPowerShell(ctx context.Context, script string) (string, error) {
	return fixedCommand(ctx, "powershell", "-NoProfile", "-Command", script)
}

func fixedCommand(ctx context.Context, name string, args ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	output, err := exec.CommandContext(runCtx, name, args...).Output()
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(output)), nil
}

func readProcLine(path, key string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, key) {
			return strings.TrimSpace(strings.TrimPrefix(line, key))
		}
	}

	return ""
}

func countProcLines(path, key string) int {
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer file.Close()

	count := 0
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), key) {
			count++
		}
	}

	return count
}

func parseMemKB(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return "0"
	}

	return fields[0]
}

func asFloat(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case string:
		parsed, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed
	default:
		return 0
	}
}

func asString(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func round2(value float64) float64 {
	return float64(int(value*100+0.5)) / 100
}

func formatBytes(bytes int64, decimals int) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(bytes)
	factor := 0
	for value >= 1024 && factor < len(units)-1 {
		value /= 1024
		factor++
	}

	return fmt.Sprintf("%.*f %s", decimals, value, units[factor])
}

// RedisMonitor assembles the Redis monitor payload the PHP
// ServerMonitor::getRedisInfo builds. When Redis is unavailable the endpoint
// still answers with a zeroed payload instead of failing.
func RedisMonitor(ctx context.Context) map[string]any {
	out := map[string]any{
		"uptime_in_seconds":          int64(0),
		"connected_clients":          int64(0),
		"used_memory":                "0.00 B",
		"memory_fragmentation_ratio": "0.00",
		"total_commands_processed":   int64(0),
		"total_connections_received": int64(0),
		"keyspace_hits":              int64(0),
		"keyspace_misses":            int64(0),
		"hit_rate":                   float64(0),
		"variable":                   map[string]any{},
		"data":                       map[string]any{},
	}

	client, err := defaultClient(ctx)
	if err != nil || client == nil {
		return out
	}

	infoCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()

	info, err := client.Info(infoCtx).Result()
	if err != nil {
		return out
	}

	vars := make(map[string]string)
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if key, value, ok := strings.Cut(line, ":"); ok {
			vars[key] = strings.TrimSpace(value)
		}
	}

	out["variable"] = vars
	out["uptime_in_seconds"] = parseInt(vars["uptime_in_seconds"])
	out["connected_clients"] = parseInt(vars["connected_clients"])
	out["total_commands_processed"] = parseInt(vars["total_commands_processed"])
	out["total_connections_received"] = parseInt(vars["total_connections_received"])
	hits := parseInt(vars["keyspace_hits"])
	misses := parseInt(vars["keyspace_misses"])
	out["keyspace_hits"] = hits
	out["keyspace_misses"] = misses
	if hits+misses > 0 {
		out["hit_rate"] = round2(float64(hits) / float64(hits+misses) * 100)
	}
	if ratio, ok := vars["mem_fragmentation_ratio"]; ok {
		if value, err := strconv.ParseFloat(ratio, 64); err == nil {
			out["memory_fragmentation_ratio"] = round2(value)
		}
	}
	if used, err := strconv.ParseFloat(vars["used_memory"], 64); err == nil {
		out["used_memory"] = formatBytes(int64(used), 2)
	}

	keys := make(map[string]any)
	var cursor uint64
	for scanned := 0; scanned < 100; {
		page, next, err := client.Scan(infoCtx, cursor, "", 50).Result()
		if err != nil {
			break
		}
		for _, key := range page {
			if scanned >= 100 {
				break
			}
			if value, err := client.Get(infoCtx, key).Result(); err == nil {
				keys[key] = value
			}
			scanned++
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	out["data"] = keys

	return out
}

// defaultClient guards redis.From against contexts without an application
// scope or an unconfigured default connection.
func defaultClient(ctx context.Context) (client redis.Client, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			client, err = nil, fmt.Errorf("redis unavailable: %v", recovered)
		}
	}()

	return redis.From(ctx), nil
}

func parseInt(text string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0
	}

	return value
}
