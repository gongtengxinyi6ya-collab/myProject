package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"educloud/pkg/cache"
	"educloud/pkg/config"
	"educloud/pkg/httpserver"
	"educloud/pkg/jwtutil"
	"educloud/pkg/middleware"
	"educloud/pkg/response"

	"github.com/gin-gonic/gin"
)

// 路由表：前缀 -> 后端服务地址（可通过环境变量覆盖，适配 K8s Service 名称）
type route struct {
	prefix   string
	envKey   string
	default_ string
}

var routes = []route{
	{prefix: "/api/v1/auth", envKey: "AUTH_SERVICE_URL", default_: "http://127.0.0.1:8081"},
	{prefix: "/api/v1/admin/users", envKey: "AUTH_SERVICE_URL", default_: "http://127.0.0.1:8081"},
	{prefix: "/api/v1/resources", envKey: "RESOURCE_SERVICE_URL", default_: "http://127.0.0.1:8082"},
	{prefix: "/api/v1/my", envKey: "RESOURCE_SERVICE_URL", default_: "http://127.0.0.1:8082"},
	{prefix: "/api/v1/admin/resources", envKey: "RESOURCE_SERVICE_URL", default_: "http://127.0.0.1:8082"},
	{prefix: "/api/v1/admin/stats", envKey: "RESOURCE_SERVICE_URL", default_: "http://127.0.0.1:8082"},
	{prefix: "/api/v1/admin/audits", envKey: "RESOURCE_SERVICE_URL", default_: "http://127.0.0.1:8082"},
	{prefix: "/api/v1/search", envKey: "SEARCH_SERVICE_URL", default_: "http://127.0.0.1:8083"},
	{prefix: "/api/v1/notifications", envKey: "NOTIFICATION_SERVICE_URL", default_: "http://127.0.0.1:8084"},
}

// 默认受信代理网段：本机回环、Docker 网桥、集群内网（web/Nginx 位于这些地址之后）
const defaultTrustedProxies = "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"

// 内存限流器（固定窗口，按 IP；Redis 不可用时的本地回退，每个网关副本独立计数）
type rateLimiter struct {
	mu      sync.Mutex
	window  time.Duration
	limit   int
	buckets map[string]*bucket
}

type bucket struct {
	count int
	reset time.Time
}

func newRateLimiter(window time.Duration, limit int) *rateLimiter {
	rl := &rateLimiter{window: window, limit: limit, buckets: make(map[string]*bucket)}
	go func() {
		for range time.Tick(time.Minute) {
			rl.mu.Lock()
			now := time.Now()
			for k, b := range rl.buckets {
				if now.After(b.reset) {
					delete(rl.buckets, k)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[key]
	if !ok || now.After(b.reset) {
		rl.buckets[key] = &bucket{count: 1, reset: now.Add(rl.window)}
		return true
	}
	if b.count >= rl.limit {
		return false
	}
	b.count++
	return true
}

// parseCIDRs 解析受信代理网段列表
func parseCIDRs(v string) []*net.IPNet {
	out := []*net.IPNet{}
	for _, s := range strings.Split(v, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			if ip := net.ParseIP(s); ip != nil {
				if ip.To4() != nil {
					s += "/32"
				} else {
					s += "/128"
				}
			}
		}
		if _, cidr, err := net.ParseCIDR(s); err == nil {
			out = append(out, cidr)
		}
	}
	return out
}

func inCIDRs(ip net.IP, cidrs []*net.IPNet) bool {
	for _, c := range cidrs {
		if c.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP 计算限流键：只有当 TCP 对端是受信代理（Nginx/Ingress）时才采信其写入的
// X-Real-IP / X-Forwarded-For 最右值；直连客户端一律使用 TCP 对端地址，防止伪造 XFF 绕过限流。
func clientIP(c *gin.Context, trusted []*net.IPNet) string {
	peer := c.RemoteIP()
	if peer == "" {
		return "unknown"
	}
	peerIP := net.ParseIP(peer)
	if peerIP == nil || !inCIDRs(peerIP, trusted) {
		return peer
	}
	if real := strings.TrimSpace(c.GetHeader("X-Real-IP")); net.ParseIP(real) != nil {
		return real
	}
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if last := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(last) != nil {
			return last
		}
	}
	return peer
}

type ginCtxKey struct{}

const rateLimitPerSecond = 200 // 每 IP 每秒请求上限

func main() {
	gin.SetMode(gin.ReleaseMode)
	secret := config.JWTSecret()
	rl := newRateLimiter(time.Second, rateLimitPerSecond) // 本地回退限流器
	redisC := cache.Init(config.RedisAddr())              // Redis 分布式限流（多副本共享计数），不可用时回退本地
	defer redisC.Close()
	trusted := parseCIDRs(config.Get("TRUSTED_PROXIES", defaultTrustedProxies))

	// 统一代理 Transport：连接/响应头超时，避免后端挂起时请求无限等待
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:          200,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}

	proxies := make(map[string]*httputil.ReverseProxy)
	for _, rt := range routes {
		if _, ok := proxies[rt.prefix]; ok {
			continue
		}
		targetStr := config.Get(rt.envKey, rt.default_)
		u, err := url.Parse(targetStr)
		if err != nil {
			log.Fatalf("bad target %s for %s: %v", targetStr, rt.prefix, err)
		}
		p := httputil.NewSingleHostReverseProxy(u)
		p.Transport = transport
		p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("[gateway] proxy %s -> %s failed: %v", r.URL.Path, targetStr, err)
			if ginCtx, ok := r.Context().Value(ginCtxKey{}).(*gin.Context); ok && ginCtx != nil {
				response.BadGateway(ginCtx, "服务暂时不可用，请稍后重试")
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"code":50200,"message":"服务暂时不可用，请稍后重试"}`))
		}
		p.ModifyResponse = func(resp *http.Response) error {
			if resp.StatusCode >= 500 {
				log.Printf("[gateway] upstream %s status=%d", resp.Request.URL.Path, resp.StatusCode)
			}
			return nil
		}
		proxies[rt.prefix] = p
		log.Printf("gateway route %s -> %s", rt.prefix, targetStr)
	}

	r := gin.New()
	if tp := config.Get("TRUSTED_PROXIES", defaultTrustedProxies); tp == "" {
		_ = r.SetTrustedProxies(nil)
	} else if err := r.SetTrustedProxies(splitTrim(tp)); err != nil {
		log.Printf("[gateway] invalid TRUSTED_PROXIES (%s): %v", tp, err)
	}
	r.Use(gin.Recovery(), middleware.CORS())

	// 限流中间件：探针与 CORS 预检豁免
	// 优先使用 Redis 固定窗口计数（多网关副本共享同一 IP 的 200 req/s 额度）；
	// Redis 未配置或调用失败时 fail-open 回退到本地内存限流器。
	r.Use(func(c *gin.Context) {
		p := c.Request.URL.Path
		if c.Request.Method == http.MethodOptions || p == "/healthz" || p == "/readyz" {
			c.Next()
			return
		}
		ip := clientIP(c, trusted)
		allowed := false
		if redisC.Enabled() {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 150*time.Millisecond)
			ok, err := redisC.Allow(ctx, cache.KeyRateLimit(ip), rateLimitPerSecond, time.Second)
			cancel()
			if err == nil {
				allowed = ok
			} else {
				allowed = rl.allow(ip)
			}
		} else {
			allowed = rl.allow(ip)
		}
		if !allowed {
			response.TooManyRequests(c, "请求过于频繁，请稍后重试")
			return
		}
		c.Next()
	})

	r.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"service": "gateway", "status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		// Redis 不可用不影响就绪（限流自动回退本地），状态中如实报告
		redisState := "disabled"
		if redisC.Enabled() {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 500*time.Millisecond)
			if err := redisC.Ping(ctx); err != nil {
				redisState = "degraded"
			} else {
				redisState = "ok"
			}
			cancel()
		}
		response.OK(c, gin.H{"service": "gateway", "status": "ready", "redis": redisState})
	})

	// JWT 校验：对需要登录的路由校验签名与有效期；下游服务用同一密钥二次校验并检查账号状态
	authCheck := func(c *gin.Context) {
		path := c.Request.URL.Path
		if isPublic(path, c.Request.Method) {
			c.Next()
			return
		}
		h := c.GetHeader("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			response.Unauthorized(c, "未登录或 token 无效")
			return
		}
		claims, err := jwtutil.Parse(secret, strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			response.Unauthorized(c, "token 无效或已过期")
			return
		}
		c.Set(middleware.CtxUserID, claims.UserID)
		c.Set(middleware.CtxUsername, claims.Username)
		c.Set(middleware.CtxRole, claims.Role)
		c.Set(middleware.CtxTokenVersion, claims.TokenVersion)
		c.Next()
	}

	// 统一转发
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		// 匹配最长前缀
		var matched *route
		for i := range routes {
			rt := &routes[i]
			if path == rt.prefix || strings.HasPrefix(path, rt.prefix+"/") {
				if matched == nil || len(rt.prefix) > len(matched.prefix) {
					matched = rt
				}
			}
		}
		if matched == nil {
			response.NotFound(c, "接口不存在")
			return
		}
		authCheck(c)
		if c.IsAborted() {
			return
		}
		// 清除客户端可能伪造的身份头：下游服务一律自行解析 JWT，不信任任何 X-User-* 头
		c.Request.Header.Del("X-User-Id")
		c.Request.Header.Del("X-User-Name")
		c.Request.Header.Del("X-User-Role")
		// 生成/透传 TraceId，便于跨服务排查
		tid := c.GetString(middleware.CtxTraceID)
		if tid == "" {
			tid = strings.TrimSpace(c.GetHeader("X-Trace-Id"))
		}
		if tid == "" {
			tid = newTraceID()
		}
		c.Set(middleware.CtxTraceID, tid)
		c.Request.Header.Set("X-Trace-Id", tid)

		req := c.Request.WithContext(context.WithValue(c.Request.Context(), ginCtxKey{}, c))
		proxies[matched.prefix].ServeHTTP(c.Writer, req)
	})

	srv := &http.Server{
		Addr:              ":" + config.Get("PORT", "8080"),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	httpserver.Run(srv, "gateway")
}

func splitTrim(v string) []string {
	out := []string{}
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func newTraceID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "trace-fallback"
	}
	return hex.EncodeToString(b)
}

// isPublic 判断是否公开接口（无需登录）
func isPublic(path, method string) bool {
	// 注册/登录始终公开
	if method == http.MethodPost && (path == "/api/v1/auth/register" || path == "/api/v1/auth/login") {
		return true
	}
	if method == http.MethodGet {
		// 公开读取：资源列表/详情、评论列表、检索、热门、分面
		if path == "/api/v1/resources" ||
			strings.HasPrefix(path, "/api/v1/resources/") ||
			strings.HasPrefix(path, "/api/v1/search") ||
			path == "/healthz" || path == "/readyz" {
			return true
		}
	}
	return false
}
