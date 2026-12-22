package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"educloud/pkg/cache"
	"educloud/pkg/jwtutil"
	"educloud/pkg/model"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_pragma=busy_timeout(5000)"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// 每个测试独立库：用随机 DSN 避免缓存共享
	sqlDB, _ := db.DB()
	sqlDB.Close()
	db, err = gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestCachedUserChecker(t *testing.T) {
	db := newTestDB(t)
	mr := miniredis.RunT(t)
	c := cache.Init(mr.Addr())
	defer c.Close()

	u := model.User{Username: "alice", PasswordHash: "x", Role: model.RoleStudent, Status: model.StatusActive, TokenVersion: 0}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	check := CachedUserChecker(db, c)
	ctx := context.Background()

	// 首次校验：缓存未命中 → 查询 DB 并回填缓存
	if err := check(ctx, u.ID, 0); err != nil {
		t.Fatalf("active user should pass: %v", err)
	}
	if !mr.Exists(cache.KeyUserState(u.ID)) {
		t.Fatal("user state should be cached after first check")
	}
	// 命中缓存：即使 DB 中已禁用，只要缓存未刷新仍按缓存判断（模拟 TTL 内读到旧值）
	if err := db.Model(&u).Update("status", model.StatusDisabled).Error; err != nil {
		t.Fatal(err)
	}
	if err := check(ctx, u.ID, 0); err != nil {
		t.Fatalf("should serve from cache before invalidation: %v", err)
	}
	// 缓存失效（如管理员禁用后 auth 刷新/删除）→ 回退 DB 读到 disabled
	mr.Del(cache.KeyUserState(u.ID))
	if err := check(ctx, u.ID, 0); err == nil {
		t.Fatal("disabled user should be rejected after cache invalidation")
	}
	// token 版本不一致同样拒绝（版本在 DB 中已更新并回填）
	if err := db.Model(&u).Updates(map[string]any{"status": model.StatusActive, "token_version": 2}).Error; err != nil {
		t.Fatal(err)
	}
	mr.Del(cache.KeyUserState(u.ID))
	if err := check(ctx, u.ID, 0); err == nil {
		t.Fatal("stale token version should be rejected")
	}
	if err := check(ctx, u.ID, 2); err != nil {
		t.Fatalf("current token version should pass: %v", err)
	}
	// 不存在的用户
	if err := check(ctx, 9999, 0); err == nil {
		t.Fatal("missing user should be rejected")
	}
	// Redis 不可用（禁用客户端）时回退 DB，不影响校验
	checkNoRedis := CachedUserChecker(db, cache.Init(""))
	if err := checkNoRedis(ctx, u.ID, 2); err != nil {
		t.Fatalf("fallback to DB should pass: %v", err)
	}
	if err := checkNoRedis(ctx, u.ID, 1); err == nil {
		t.Fatal("fallback to DB should reject stale token")
	}
}

func TestAuthAndOptionalAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := newTestDB(t)
	u := model.User{Username: "bob", PasswordHash: "x", Role: model.RoleTeacher, Status: model.StatusActive}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	const secret = "s3cret"
	tok, _ := jwtutil.Generate(secret, u.ID, u.Username, u.Role, 0, time.Hour)

	newCtx := func(auth string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/my/resources", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		c.Request = req
		return c
	}

	// 无 token → 401
	c := newCtx("")
	Auth(secret)(c)
	if c.Writer.Status() != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", c.Writer.Status())
	}
	// 有效 token → 写入上下文
	c = newCtx("Bearer " + tok)
	Auth(secret, DBUserChecker(db))(c)
	if GetUserID(c) != u.ID || GetRole(c) != model.RoleTeacher || GetUsername(c) != "bob" {
		t.Fatalf("context not populated: uid=%d role=%s name=%s", GetUserID(c), GetRole(c), GetUsername(c))
	}
	if c.Writer.Status() != http.StatusOK {
		t.Fatalf("valid token status = %d", c.Writer.Status())
	}
	// RequireRole：角色匹配放行，不匹配 403
	c = newCtx("Bearer " + tok)
	Auth(secret, DBUserChecker(db))(c)
	RequireRole(model.RoleTeacher)(c)
	if c.Writer.Status() != http.StatusOK {
		t.Fatalf("teacher role should pass, status = %d", c.Writer.Status())
	}
	c = newCtx("Bearer " + tok)
	Auth(secret, DBUserChecker(db))(c)
	RequireRole(model.RoleAdmin)(c)
	if c.Writer.Status() != http.StatusForbidden {
		t.Fatalf("teacher accessing admin role status = %d", c.Writer.Status())
	}
	// OptionalAuth：无 token 匿名放行且不设置用户
	c = newCtx("")
	OptionalAuth(secret)(c)
	if c.IsAborted() || GetUserID(c) != 0 {
		t.Fatalf("optional auth should allow anonymous: aborted=%v uid=%d", c.IsAborted(), GetUserID(c))
	}
	// OptionalAuth：有效 token 解析出用户
	c = newCtx("Bearer " + tok)
	OptionalAuth(secret, DBUserChecker(db))(c)
	if GetUserID(c) != u.ID {
		t.Fatalf("optional auth uid = %d, want %d", GetUserID(c), u.ID)
	}
}
