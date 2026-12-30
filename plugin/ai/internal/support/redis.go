package support

import (
	"context"
	"errors"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.laravel.com/redis"
)

// KV is the minimal Redis surface used by the AI plugin. Redis is used when
// configured on the application context; a process-local store provides an
// equivalent fallback for CLI commands and tests.
type KV interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	Incr(ctx context.Context, key string) (int64, error)
	Expire(ctx context.Context, key string, ttl time.Duration) error
	RPush(ctx context.Context, key, value string) error
	LPop(ctx context.Context, key string) (string, bool, error)
	LRange(ctx context.Context, key string, start, stop int) ([]string, error)
	LTrim(ctx context.Context, key string, start, stop int) error
	Publish(ctx context.Context, channel, message string) error
	Subscribe(ctx context.Context, channels ...string) (<-chan string, func(), error)
}

var (
	memoryKV       = newMemKV()
	fallbackMu     sync.Mutex
	fallbackClient goredis.UniversalClient
)

// Store returns the Redis-backed KV when Redis is available: either from the
// host application context or from a shared client built from REDIS_URL /
// REDIS_HOST. Raw handlers (WebSocket upgrades) and background workers do not
// carry the application scope, so they must still reach the same Redis that
// HTTP requests use for tickets, stream buffers and pub/sub.
func Store(ctx context.Context) KV {
	if ctx != nil {
		if client := safeRedisFrom(ctx); client != nil {
			return redisKV{client: client}
		}
	}
	if client := externalRedis(); client != nil {
		return redisKV{client: client}
	}
	return memoryKV
}

func externalRedis() goredis.UniversalClient {
	client := redisClientFromEnv()
	if client == nil {
		return nil
	}
	fallbackMu.Lock()
	defer fallbackMu.Unlock()
	if fallbackClient != nil {
		return fallbackClient
	}
	fallbackClient = client
	return fallbackClient
}

// redisClientFromEnv builds the Redis client from REDIS_URL/REDIS_HOST and
// returns nil when unconfigured or unreachable.
func redisClientFromEnv() goredis.UniversalClient {
	url := strings.TrimSpace(os.Getenv("REDIS_URL"))
	host := strings.TrimSpace(os.Getenv("REDIS_HOST"))
	if url == "" && host == "" {
		for _, name := range envCandidates() {
			if v := readEnvFile(name, "REDIS_URL"); v != "" {
				url = v
				break
			}
			if v := readEnvFile(name, "REDIS_HOST"); v != "" {
				host = v
				break
			}
		}
	}
	var opts *goredis.Options
	if url != "" {
		parsed, err := goredis.ParseURL(url)
		if err != nil {
			return nil
		}
		// Older .env files carry a bare REDIS_URL without credentials plus a
		// separate REDIS_PASSWORD; fill the password in so NOAUTH doesn't leak
		// as an opaque 500 on the ws ticket endpoint.
		fillRedisPassword(parsed)
		opts = parsed
	} else if host != "" {
		port := strings.TrimSpace(os.Getenv("REDIS_PORT"))
		if port == "" {
			for _, name := range envCandidates() {
				if v := readEnvFile(name, "REDIS_PORT"); v != "" {
					port = v
					break
				}
			}
		}
		if port == "" {
			port = "6379"
		}
		opts = &goredis.Options{
			Addr:     net.JoinHostPort(host, port),
			Password: envPassword(),
		}
	} else {
		return nil
	}
	opts.ContextTimeoutEnabled = true
	client := goredis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if client.Ping(pingCtx).Err() == nil {
		return client
	}
	_ = client.Close()
	return nil
}

// envPassword reads REDIS_PASSWORD from the process environment, falling back
// to the same .env candidates used for REDIS_URL/REDIS_HOST.
func envPassword() string {
	if v := strings.TrimSpace(os.Getenv("REDIS_PASSWORD")); v != "" {
		return v
	}
	for _, name := range envCandidates() {
		if v := strings.TrimSpace(readEnvFile(name, "REDIS_PASSWORD")); v != "" {
			return v
		}
	}
	return ""
}

func fillRedisPassword(opts *goredis.Options) {
	if opts == nil || opts.Password != "" {
		return
	}
	opts.Password = envPassword()
}

func safeRedisFrom(ctx context.Context) (client goredis.UniversalClient) {
	defer func() {
		if recover() != nil {
			client = nil
		}
	}()
	return redis.From(ctx)
}

// MemoryStore exposes the process-local store for deterministic tests.
func MemoryStore() KV { return memoryKV }

type redisKV struct{ client goredis.UniversalClient }

func (k redisKV) Get(ctx context.Context, key string) (string, bool, error) {
	v, err := k.client.Get(ctx, key).Result()
	if errors.Is(err, goredis.Nil) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (k redisKV) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return k.client.Set(ctx, key, value, ttl).Err()
}

func (k redisKV) Del(ctx context.Context, key string) error {
	return k.client.Del(ctx, key).Err()
}

func (k redisKV) Exists(ctx context.Context, key string) (bool, error) {
	n, err := k.client.Exists(ctx, key).Result()
	return n > 0, err
}

func (k redisKV) Incr(ctx context.Context, key string) (int64, error) {
	return k.client.Incr(ctx, key).Result()
}

func (k redisKV) Expire(ctx context.Context, key string, ttl time.Duration) error {
	return k.client.Expire(ctx, key, ttl).Err()
}

func (k redisKV) RPush(ctx context.Context, key, value string) error {
	return k.client.RPush(ctx, key, value).Err()
}

func (k redisKV) LPop(ctx context.Context, key string) (string, bool, error) {
	v, err := k.client.LPop(ctx, key).Result()
	if errors.Is(err, goredis.Nil) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (k redisKV) LRange(ctx context.Context, key string, start, stop int) ([]string, error) {
	return k.client.LRange(ctx, key, int64(start), int64(stop)).Result()
}

func (k redisKV) LTrim(ctx context.Context, key string, start, stop int) error {
	return k.client.LTrim(ctx, key, int64(start), int64(stop)).Err()
}

func (k redisKV) Publish(ctx context.Context, channel, message string) error {
	return k.client.Publish(ctx, channel, message).Err()
}

func (k redisKV) Subscribe(ctx context.Context, channels ...string) (<-chan string, func(), error) {
	sub := k.client.Subscribe(ctx, channels...)
	out := make(chan string, 64)
	go func() {
		defer close(out)
		for msg := range sub.Channel() {
			select {
			case out <- msg.Payload:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, func() { _ = sub.Close() }, nil
}

type memEntry struct {
	val    string
	list   []string
	expire time.Time
}

type memKV struct {
	mu   sync.Mutex
	data map[string]*memEntry
	subs map[string]map[chan string]struct{}
}

func newMemKV() *memKV {
	return &memKV{data: map[string]*memEntry{}, subs: map[string]map[chan string]struct{}{}}
}

func (m *memKV) get(key string) *memEntry {
	e, ok := m.data[key]
	if !ok {
		return nil
	}
	if !e.expire.IsZero() && time.Now().After(e.expire) {
		delete(m.data, key)
		return nil
	}
	return e
}

func (m *memKV) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		return "", false, nil
	}
	return e.val, true, nil
}

func (m *memKV) Set(_ context.Context, key, value string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := &memEntry{val: value}
	if ttl > 0 {
		e.expire = time.Now().Add(ttl)
	}
	m.data[key] = e
	return nil
}

func (m *memKV) Del(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

func (m *memKV) Exists(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.get(key) != nil, nil
}

func (m *memKV) Incr(_ context.Context, key string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	var n int64
	if e != nil {
		n = Int64Of(e.val)
	}
	n++
	if e == nil {
		e = &memEntry{}
		m.data[key] = e
	}
	e.val = strconv.FormatInt(n, 10)
	return n, nil
}

func (m *memKV) Expire(_ context.Context, key string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.get(key); e != nil {
		if ttl > 0 {
			e.expire = time.Now().Add(ttl)
		} else {
			e.expire = time.Time{}
		}
	}
	return nil
}

func (m *memKV) RPush(_ context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		e = &memEntry{}
		m.data[key] = e
	}
	e.list = append(e.list, value)
	return nil
}

func (m *memKV) LPop(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil || len(e.list) == 0 {
		return "", false, nil
	}
	v := e.list[0]
	e.list = e.list[1:]
	return v, true, nil
}

func (m *memKV) LRange(_ context.Context, key string, start, stop int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		return nil, nil
	}
	list := e.list
	if start < 0 {
		start = len(list) + start
	}
	if stop < 0 {
		stop = len(list) + stop
	}
	if start < 0 {
		start = 0
	}
	if stop >= len(list) {
		stop = len(list) - 1
	}
	if start > stop || start >= len(list) {
		return nil, nil
	}
	return append([]string(nil), list[start:stop+1]...), nil
}

func (m *memKV) LTrim(_ context.Context, key string, start, stop int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.get(key)
	if e == nil {
		return nil
	}
	list := e.list
	if start < 0 {
		start = len(list) + start
	}
	if stop < 0 {
		stop = len(list) + stop
	}
	if start < 0 {
		start = 0
	}
	if stop >= len(list) {
		stop = len(list) - 1
	}
	if start > stop {
		e.list = nil
	} else {
		e.list = append([]string(nil), list[start:stop+1]...)
	}
	return nil
}

func (m *memKV) Publish(_ context.Context, channel, message string) error {
	m.mu.Lock()
	targets := make([]chan string, 0, len(m.subs[channel]))
	for ch := range m.subs[channel] {
		targets = append(targets, ch)
	}
	m.mu.Unlock()
	for _, ch := range targets {
		select {
		case ch <- message:
		default:
		}
	}
	return nil
}

func (m *memKV) Subscribe(ctx context.Context, channels ...string) (<-chan string, func(), error) {
	ch := make(chan string, 64)
	m.mu.Lock()
	for _, name := range channels {
		if m.subs[name] == nil {
			m.subs[name] = map[chan string]struct{}{}
		}
		m.subs[name][ch] = struct{}{}
	}
	names := append([]string(nil), channels...)
	m.mu.Unlock()
	cancel := func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, name := range names {
			delete(m.subs[name], ch)
		}
	}
	go func() {
		<-ctx.Done()
		cancel()
	}()
	return ch, cancel, nil
}

// SortedKeys returns deterministic sorted map keys (used by error dictionaries).
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
