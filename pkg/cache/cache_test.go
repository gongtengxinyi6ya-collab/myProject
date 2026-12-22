package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func newTestCache(t *testing.T) (*Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	c := Init(mr.Addr())
	if !c.Enabled() {
		t.Fatal("client should be enabled")
	}
	t.Cleanup(func() { c.Close() })
	return c, mr
}

func TestJSONRoundTripAndTTL(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	// 未命中
	var got UserState
	if c.GetJSON(ctx, KeyUserState(7), &got) {
		t.Fatal("empty key should miss")
	}
	// 写入 + 读取
	c.SetJSON(ctx, KeyUserState(7), UserState{Status: "active", Ver: 2}, 30*time.Second)
	if !c.GetJSON(ctx, KeyUserState(7), &got) || got.Status != "active" || got.Ver != 2 {
		t.Fatalf("round trip failed: %+v", got)
	}
	if ttl := mr.TTL(KeyUserState(7)); ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("unexpected TTL %v", ttl)
	}
	// 过期后自动未命中
	mr.FastForward(31 * time.Second)
	if c.GetJSON(ctx, KeyUserState(7), &got) {
		t.Fatal("expired key should miss")
	}
	// Del 主动失效
	c.SetJSON(ctx, KeyFacets(), map[string]int{"n": 1}, time.Minute)
	if err := c.Del(ctx, SearchCacheKeys()...); err != nil {
		t.Fatalf("del: %v", err)
	}
	if mr.Exists(KeyFacets()) {
		t.Fatal("facets key should be deleted")
	}
}

func TestAllowFixedWindow(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	// 1 秒窗口内最多 3 次
	for i := 0; i < 3; i++ {
		ok, err := c.Allow(ctx, KeyRateLimit("1.2.3.4"), 3, time.Second)
		if err != nil || !ok {
			t.Fatalf("call %d: ok=%v err=%v", i+1, ok, err)
		}
	}
	ok, err := c.Allow(ctx, KeyRateLimit("1.2.3.4"), 3, time.Second)
	if err != nil || ok {
		t.Fatalf("4th call should be denied: ok=%v err=%v", ok, err)
	}
	// 其它 IP 独立计数
	if ok, err := c.Allow(ctx, KeyRateLimit("5.6.7.8"), 3, time.Second); err != nil || !ok {
		t.Fatalf("other IP should pass: ok=%v err=%v", ok, err)
	}
	// 窗口过期后重新计数
	mr.FastForward(1100 * time.Millisecond)
	if ok, err := c.Allow(ctx, KeyRateLimit("1.2.3.4"), 3, time.Second); err != nil || !ok {
		t.Fatalf("after window should pass: ok=%v err=%v", ok, err)
	}
	// 登录专项键与全站键分开计数
	if KeyAuthRateLimit("1.2.3.4") == KeyRateLimit("1.2.3.4") {
		t.Fatal("auth rate limit key must differ from global key")
	}
}

func TestFailOpenCircuitBreaker(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	// 模拟 Redis 故障：Allow 返回错误，并进入熔断冷却
	mr.SetError("ERR simulated outage")
	if ok, err := c.Allow(ctx, KeyRateLimit("9.9.9.9"), 5, time.Second); err == nil || ok {
		t.Fatalf("outage should return error: ok=%v err=%v", ok, err)
	}
	if c.available() {
		t.Fatal("client should be in cooldown after a failure")
	}
	// 冷却期内直接短路：GetJSON 未命中、SetJSON/Del 静默、Allow 返回 unavailable，且不触碰 Redis
	if c.GetJSON(ctx, KeyFacets(), &struct{}{}) {
		t.Fatal("GetJSON during cooldown should miss")
	}
	c.SetJSON(ctx, KeyFacets(), 1, time.Minute)
	if err := c.Del(ctx, KeyFacets()); err != nil {
		t.Fatalf("Del during cooldown should be a no-op, got %v", err)
	}
	if _, err := c.Allow(ctx, KeyRateLimit("9.9.9.9"), 5, time.Second); err == nil {
		t.Fatal("Allow during cooldown should report unavailable")
	}
	// 模拟冷却期结束 + Redis 恢复：Ping 不受熔断短路，成功后可恢复
	c.downUntil.Store(time.Now().Add(-time.Second).UnixNano())
	mr.SetError("")
	if err := c.Ping(ctx); err != nil {
		t.Fatalf("ping after recovery: %v", err)
	}
	if !c.available() {
		t.Fatal("client should recover after successful ping")
	}
	c.SetJSON(ctx, KeyFacets(), "ok", time.Minute)
	var s string
	if !c.GetJSON(ctx, KeyFacets(), &s) || s != "ok" {
		t.Fatalf("GetJSON after recovery failed: %q", s)
	}
}

func TestDisabledClient(t *testing.T) {
	c := Init("")
	if c.Enabled() {
		t.Fatal("empty addr should yield disabled client")
	}
	ctx := context.Background()
	if c.GetJSON(ctx, KeyFacets(), &struct{}{}) {
		t.Fatal("disabled client should always miss")
	}
	c.SetJSON(ctx, KeyFacets(), 1, time.Minute) // no panic
	if _, err := c.Allow(ctx, KeyRateLimit("x"), 1, time.Second); err == nil {
		t.Fatal("disabled client allow should return error")
	}
	if err := c.Ping(ctx); err == nil {
		t.Fatal("disabled client ping should return error")
	}
	if err := c.SetJSONErr(ctx, KeyFacets(), 1, time.Minute); err == nil {
		t.Fatal("disabled client SetJSONErr should return error")
	}
	c.Close() // nil-safe
	var nilC *Client
	nilC.Close()
}

func TestSetJSONErr(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()
	if err := c.SetJSONErr(ctx, KeyUserState(1), UserState{Status: "disabled", Ver: 1}, UserStateTTL); err != nil {
		t.Fatalf("SetJSONErr: %v", err)
	}
	var st UserState
	if !c.GetJSON(ctx, KeyUserState(1), &st) || st.Status != "disabled" {
		t.Fatalf("unexpected cache value: %+v", st)
	}
	// 写入失败应返回错误（auth 据此回退删除键）
	mr.SetError("ERR write failed")
	err := c.SetJSONErr(ctx, KeyUserState(1), UserState{Status: "active", Ver: 2}, UserStateTTL)
	if err == nil {
		t.Fatal("SetJSONErr should surface redis errors")
	}
}
