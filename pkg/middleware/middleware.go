package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"educloud/pkg/cache"
	"educloud/pkg/jwtutil"
	"educloud/pkg/model"
	"educloud/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	CtxUserID       = "user_id"
	CtxUsername     = "username"
	CtxRole         = "role"
	CtxTokenVersion = "token_version"
	CtxTraceID      = "trace_id"
)

// CORS 跨域与 TraceID
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		if tid := c.GetHeader("X-Trace-Id"); tid != "" {
			c.Set(CtxTraceID, tid)
		}
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Trace-Id")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// UserChecker 校验 token 携带的用户仍然可用（存在、未被禁用、token 版本一致）
type UserChecker func(ctx context.Context, uid uint, tokenVersion int) error

// DBUserChecker 基于 users 表的校验器：账号被禁用或 token 版本变化后，旧 token 立即失效
func DBUserChecker(db *gorm.DB) UserChecker {
	return func(ctx context.Context, uid uint, tokenVersion int) error {
		var u model.User
		err := db.WithContext(ctx).Select("id", "status", "token_version").First(&u, uid).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("账号不存在")
			}
			return errors.New("校验账号状态失败")
		}
		if u.Status != model.StatusActive {
			return errors.New("账号已被禁用")
		}
		if u.TokenVersion != tokenVersion {
			return errors.New("登录状态已失效，请重新登录")
		}
		return nil
	}
}

// CachedUserChecker 优先读取 Redis 中的账号状态缓存（status + token_version，TTL 30s），
// 未命中或 Redis 不可用时回退查询数据库并回填缓存。
// 管理员变更账号状态时 auth 服务会立即删除对应缓存键，因此禁用/版本变化仍即时生效。
func CachedUserChecker(db *gorm.DB, c *cache.Client) UserChecker {
	return func(ctx context.Context, uid uint, tokenVersion int) error {
		if c != nil && c.Enabled() {
			var st cache.UserState
			if c.GetJSON(ctx, cache.KeyUserState(uid), &st) {
				if st.Status != model.StatusActive {
					return errors.New("账号已被禁用")
				}
				if st.Ver != tokenVersion {
					return errors.New("登录状态已失效，请重新登录")
				}
				return nil
			}
		}
		var u model.User
		err := db.WithContext(ctx).Select("id", "status", "token_version").First(&u, uid).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("账号不存在")
			}
			return errors.New("校验账号状态失败")
		}
		if c != nil && c.Enabled() {
			c.SetJSON(ctx, cache.KeyUserState(u.ID), cache.UserState{Status: u.Status, Ver: u.TokenVersion}, cache.UserStateTTL)
		}
		if u.Status != model.StatusActive {
			return errors.New("账号已被禁用")
		}
		if u.TokenVersion != tokenVersion {
			return errors.New("登录状态已失效，请重新登录")
		}
		return nil
	}
}

func parseToken(c *gin.Context, secret string, check ...UserChecker) (bool, error) {
	h := c.GetHeader("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return false, nil
	}
	claims, err := jwtutil.Parse(secret, strings.TrimPrefix(h, "Bearer "))
	if err != nil {
		return false, nil
	}
	if len(check) > 0 && check[0] != nil {
		if err := check[0](c.Request.Context(), claims.UserID, claims.TokenVersion); err != nil {
			return false, err
		}
	}
	c.Set(CtxUserID, claims.UserID)
	c.Set(CtxUsername, claims.Username)
	c.Set(CtxRole, claims.Role)
	c.Set(CtxTokenVersion, claims.TokenVersion)
	return true, nil
}

// Auth 必须登录；传入 check 时额外校验账号状态（禁用账号的旧 token 会被拒绝）
func Auth(secret string, check ...UserChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := parseToken(c, secret, check...)
		if !ok {
			if err != nil {
				response.Unauthorized(c, err.Error())
			} else {
				response.Unauthorized(c, "未登录或 token 无效")
			}
			return
		}
		c.Next()
	}
}

// OptionalAuth 有 token 则解析，无 token 或 token 无效则按匿名放行
func OptionalAuth(secret string, check ...UserChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = parseToken(c, secret, check...)
		c.Next()
	}
}

// RequireRole 要求指定角色（需在 Auth 之后使用）
func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(CtxRole)
		for _, r := range roles {
			if role == r {
				c.Next()
				return
			}
		}
		response.Forbidden(c, "权限不足")
	}
}

// GetUserID 获取当前用户 ID
func GetUserID(c *gin.Context) uint {
	if v, ok := c.Get(CtxUserID); ok {
		if id, ok := v.(uint); ok {
			return id
		}
	}
	return 0
}

// GetUsername 获取当前用户名
func GetUsername(c *gin.Context) string {
	if v, ok := c.Get(CtxUsername); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// GetRole 获取当前角色
func GetRole(c *gin.Context) string {
	if v, ok := c.Get(CtxRole); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
