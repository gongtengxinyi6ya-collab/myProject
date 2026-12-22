package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// Client Redis 缓存封装：所有操作 fail-open（Redis 不可用时调用方回退数据库/本地限流），不阻塞业务。
// 内置简易熔断：一次调用失败后进入冷却期（默认 3s），冷却期内直接跳过 Redis，避免每个请求都等待超时。
type Client struct {
	rdb       *redis.Client
	downUntil atomic.Int64 // 熔断冷却截止时间（UnixNano），0 表示正常
}

const cooldown = 3 * time.Second

func (c *Client) markDown() {
	c.downUntil.Store(time.Now().Add(cooldown).UnixNano())
}

func (c *Client) markUp() {
	c.downUntil.Store(0)
}

// available 是否应尝试访问 Redis（配置存在且不在熔断冷却期）
func (c *Client) available() bool {
	if !c.Enabled() {
		return false
	}
	until := c.downUntil.Load()
	return until == 0 || time.Now().UnixNano() >= until
}

// Init 创建 Redis 客户端；addr 为空表示未配置，返回的 Client 处于禁用状态（所有读取视为未命中）
func Init(addr string) *Client {
	if addr == "" {
		log.Printf("[cache] REDIS_ADDR 未配置，缓存与分布式限流禁用")
		return &Client{}
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  300 * time.Millisecond,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
		MaxRetries:   0,
	})
	c := &Client{rdb: rdb}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		c.markDown()
		log.Printf("[cache] Redis %s 暂不可用（fail-open，按需重连）: %v", addr, err)
	} else {
		log.Printf("[cache] Redis 已连接: %s", addr)
	}
	return c
}

func (c *Client) Enabled() bool { return c != nil && c.rdb != nil }

func (c *Client) Close() {
	if c != nil && c.rdb != nil {
		_ = c.rdb.Close()
	}
}

// Ping 健康检查（不受熔断短路限制：冷却期结束后可借探针恢复）
func (c *Client) Ping(ctx context.Context) error {
	if !c.Enabled() {
		return errors.New("cache disabled")
	}
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		c.markDown()
		return err
	}
	c.markUp()
	return nil
}

// GetJSON 读取 JSON 值；未配置/熔断中/未命中/反序列化失败均返回 false
func (c *Client) GetJSON(ctx context.Context, key string, dst any) bool {
	if !c.available() {
		return false
	}
	b, err := c.rdb.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return false
	}
	if err != nil {
		c.markDown()
		return false
	}
	if err := json.Unmarshal(b, dst); err != nil {
		log.Printf("[cache] decode %s failed: %v", key, err)
		return false
	}
	return true
}

// SetJSON 写入 JSON 值（带过期时间）；失败仅记录日志并触发熔断冷却
func (c *Client) SetJSON(ctx context.Context, key string, v any, ttl time.Duration) {
	if !c.available() {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := c.rdb.Set(ctx, key, b, ttl).Err(); err != nil {
		c.markDown()
		log.Printf("[cache] set %s failed: %v", key, err)
	}
}

// SetJSONErr 写入 JSON 值并返回错误，供需要感知写入失败的场景（如账号状态即时刷新）回退
func (c *Client) SetJSONErr(ctx context.Context, key string, v any, ttl time.Duration) error {
	if !c.available() {
		return errors.New("cache unavailable")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := c.rdb.Set(ctx, key, b, ttl).Err(); err != nil {
		c.markDown()
		return err
	}
	return nil
}

// Del 删除缓存键（用于写入路径主动失效）
func (c *Client) Del(ctx context.Context, keys ...string) error {
	if !c.available() {
		return nil
	}
	if err := c.rdb.Del(ctx, keys...).Err(); err != nil {
		c.markDown()
		return err
	}
	return nil
}

// ---------- 键约定 ----------

const (
	facetsKey = "search:facets:v1"
	hotKey    = "search:hot:v1"
)

// KeyRateLimit 限流计数键（按客户端 IP）
func KeyRateLimit(ip string) string { return "rl:" + ip }

// KeyAuthRateLimit 登录/注册专项限流计数键（按客户端 IP，与全站限流分开计数）
func KeyAuthRateLimit(ip string) string { return "rl:auth:" + ip }

// KeyFacets 检索分面缓存键
func KeyFacets() string { return facetsKey }

// KeyHot 热门资源缓存键（缓存 top 50，请求时按 limit 截取）
func KeyHot() string { return hotKey }

// SearchCacheKeys 返回检索相关缓存键，供写入路径主动失效
func SearchCacheKeys() []string { return []string{facetsKey, hotKey} }

// KeyUserState 账号状态缓存键（status + token_version）
func KeyUserState(uid uint) string { return "user:state:" + strconv.FormatUint(uint64(uid), 10) }

// UserState 账号状态缓存值
type UserState struct {
	Status string `json:"status"`
	Ver    int    `json:"ver"`
}

// UserStateTTL 账号状态缓存有效期；管理员变更状态时由 auth 主动刷新
const UserStateTTL = 30 * time.Second

// ---------- 分布式限流（固定窗口，Lua 原子执行） ----------

var rateLimitScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
if current > tonumber(ARGV[1]) then
  return 0
end
return 1
`)

// Allow 分布式固定窗口限流：窗口内计数首次自增时设置过期；返回是否放行。
// Redis 异常时返回 error，由调用方回退本地限流。
func (c *Client) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	if !c.available() {
		return false, errors.New("cache unavailable")
	}
	res, err := rateLimitScript.Run(ctx, c.rdb, []string{key}, limit, window.Milliseconds()).Int()
	if err != nil {
		c.markDown()
		return false, err
	}
	return res == 1, nil
}
