package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"educloud/pkg/cache"
	"educloud/pkg/config"
	"educloud/pkg/db"
	"educloud/pkg/httpserver"
	"educloud/pkg/jwtutil"
	"educloud/pkg/middleware"
	"educloud/pkg/model"
	"educloud/pkg/response"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	store  *gorm.DB
	cacheC *cache.Client
)

type registerReq struct {
	Username string `json:"username" binding:"required,min=3,max=32"`
	Password string `json:"password" binding:"required,min=6,max=64"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
	School   string `json:"school"`
}

type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func main() {
	gin.SetMode(gin.ReleaseMode)
	secret := config.JWTSecret()
	var err error
	store, err = db.Init(config.MySQLDSN())
	if err != nil {
		log.Fatalf("db init failed: %v", err)
	}
	cacheC = cache.Init(config.RedisAddr())
	defer cacheC.Close()
	userCheck := middleware.CachedUserChecker(store, cacheC)
	seedAdmin()

	r := gin.New()
	r.Use(gin.Recovery(), middleware.CORS())

	r.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"service": "auth-service", "status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		if err := store.WithContext(c.Request.Context()).Raw("SELECT 1").Error; err != nil {
			response.Fail(c, http.StatusServiceUnavailable, response.CodeServerError, "MySQL 未就绪")
			return
		}
		response.OK(c, gin.H{"service": "auth-service", "status": "ready"})
	})

	api := r.Group("/api/v1/auth")
	{
		api.POST("/register", register)
		api.POST("/login", login)
		api.GET("/me", middleware.Auth(secret, userCheck), me)
		// 自助修改密码 / 个人资料：修改后 token_version+1 使旧 token 失效，并返回新 token 供当前端继续使用
		api.PUT("/password", middleware.Auth(secret, userCheck), changePassword)
		api.PUT("/profile", middleware.Auth(secret, userCheck), updateProfile)
	}
	// 管理端：用户列表
	admin := r.Group("/api/v1/admin")
	admin.Use(middleware.Auth(secret, userCheck), middleware.RequireRole(model.RoleAdmin))
	{
		admin.GET("/users", listUsers)
		admin.PUT("/users/:id/status", updateUserStatus)
	}

	srv := &http.Server{
		Addr:              ":" + config.Get("PORT", "8081"),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	httpserver.Run(srv, "auth-service")
}

func seedAdmin() {
	var count int64
	store.Model(&model.User{}).Where("role = ?", model.RoleAdmin).Count(&count)
	if count > 0 {
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(config.Get("ADMIN_PASSWORD", "admin123")), bcrypt.DefaultCost)
	admin := model.User{
		Username:     "admin",
		PasswordHash: string(hash),
		Nickname:     "系统管理员",
		Role:         model.RoleAdmin,
		School:       "平台运营",
		Status:       model.StatusActive,
	}
	if err := store.Create(&admin).Error; err != nil {
		log.Printf("seed admin failed: %v", err)
	} else {
		log.Printf("seeded default admin account (username=admin, password from ADMIN_PASSWORD env or default)")
	}
}

func register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.Role == "" {
		req.Role = model.RoleStudent
	}
	if req.Role != model.RoleStudent && req.Role != model.RoleTeacher {
		response.BadRequest(c, "仅允许注册学生或教师账号")
		return
	}
	var exist model.User
	if err := store.Where("username = ?", req.Username).First(&exist).Error; err == nil {
		response.Fail(c, http.StatusConflict, response.CodeConflict, "用户名已存在")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.ServerError(c, "密码处理失败")
		return
	}
	u := model.User{
		Username:     req.Username,
		PasswordHash: string(hash),
		Nickname:     req.Nickname,
		Role:         req.Role,
		School:       req.School,
		Status:       model.StatusActive,
	}
	if err := store.Create(&u).Error; err != nil {
		response.ServerError(c, "注册失败")
		return
	}
	token, _ := jwtutil.Generate(config.JWTSecret(), u.ID, u.Username, u.Role, u.TokenVersion, 24*time.Hour)
	response.OK(c, gin.H{"token": token, "user": u})
}

func login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	var u model.User
	if err := store.Where("username = ?", req.Username).First(&u).Error; err != nil {
		response.Unauthorized(c, "用户名或密码错误")
		return
	}
	if u.Status != model.StatusActive {
		response.Forbidden(c, "账号已被禁用")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		response.Unauthorized(c, "用户名或密码错误")
		return
	}
	token, _ := jwtutil.Generate(config.JWTSecret(), u.ID, u.Username, u.Role, u.TokenVersion, 24*time.Hour)
	response.OK(c, gin.H{"token": token, "user": u})
}

func me(c *gin.Context) {
	uid := middleware.GetUserID(c)
	var u model.User
	if err := store.First(&u, uid).Error; err != nil {
		response.NotFound(c, "用户不存在")
		return
	}
	response.OK(c, u)
}

func listUsers(c *gin.Context) {
	var users []model.User
	q := store.Model(&model.User{})
	if role := c.Query("role"); role != "" {
		q = q.Where("role = ?", role)
	}
	q.Order("id desc").Limit(200).Find(&users)
	response.OK(c, gin.H{"items": users, "total": len(users)})
}

func updateUserStatus(c *gin.Context) {
	var body struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "status 必须为 active 或 disabled")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "用户 ID 无效")
		return
	}
	if uint(id) == middleware.GetUserID(c) {
		response.BadRequest(c, "不能修改自己的账号状态")
		return
	}
	var u model.User
	if err := store.First(&u, uint(id)).Error; err != nil {
		response.NotFound(c, "用户不存在")
		return
	}
	if u.Role == model.RoleAdmin {
		response.Forbidden(c, "不能修改管理员账号状态")
		return
	}
	// 每次状态变化递增 token_version：被禁用账号此前签发的 token 立即失效（即使重新启用也不会复活旧 token）
	if err := store.Model(&u).Updates(map[string]any{
		"status":        body.Status,
		"token_version": gorm.Expr("token_version + 1"),
	}).Error; err != nil {
		response.ServerError(c, "更新状态失败")
		return
	}
	store.First(&u, u.ID)
	// 账号状态/token 版本变化后立即刷新（或删除）账号状态缓存，使旧 token 在所有服务上即时失效
	ctx, cancel := context.WithTimeout(c.Request.Context(), 500*time.Millisecond)
	defer cancel()
	if err := cacheC.SetJSONErr(ctx, cache.KeyUserState(u.ID), cache.UserState{Status: u.Status, Ver: u.TokenVersion}, cache.UserStateTTL); err != nil {
		_ = cacheC.Del(ctx, cache.KeyUserState(u.ID))
	}
	response.OK(c, u)
}

// changePassword 修改当前登录用户密码：校验旧密码后更新 bcrypt 哈希，
// 递增 token_version（账号状态缓存同步刷新）使所有旧 token 立即失效，并返回新 token。
func changePassword(c *gin.Context) {
	var body struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6,max=64"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "参数错误：新密码需为 6~64 位")
		return
	}
	if body.OldPassword == body.NewPassword {
		response.BadRequest(c, "新密码不能与旧密码相同")
		return
	}
	var u model.User
	if err := store.First(&u, middleware.GetUserID(c)).Error; err != nil {
		response.NotFound(c, "用户不存在")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(body.OldPassword)) != nil {
		response.BadRequest(c, "旧密码不正确")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		response.ServerError(c, "密码处理失败")
		return
	}
	if err := store.Model(&u).Updates(map[string]any{
		"password_hash": string(hash),
		"token_version": gorm.Expr("token_version + 1"),
	}).Error; err != nil {
		response.ServerError(c, "修改密码失败")
		return
	}
	store.First(&u, u.ID)
	// 与禁用账号相同：即时刷新账号状态缓存，让其他服务立刻拒绝旧 token
	ctx, cancel := context.WithTimeout(c.Request.Context(), 500*time.Millisecond)
	defer cancel()
	if err := cacheC.SetJSONErr(ctx, cache.KeyUserState(u.ID), cache.UserState{Status: u.Status, Ver: u.TokenVersion}, cache.UserStateTTL); err != nil {
		_ = cacheC.Del(ctx, cache.KeyUserState(u.ID))
	}
	token, err := jwtutil.Generate(config.JWTSecret(), u.ID, u.Username, u.Role, u.TokenVersion, 24*time.Hour)
	if err != nil {
		response.ServerError(c, "签发新 token 失败")
		return
	}
	response.OK(c, gin.H{"token": token, "user": u})
}

// updateProfile 修改当前用户的昵称与学校（用户名、角色、状态不可自助修改）
func updateProfile(c *gin.Context) {
	var body struct {
		Nickname string `json:"nickname" binding:"required,max=64"`
		School   string `json:"school" binding:"max=128"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "参数错误：昵称必填且不超过 64 字")
		return
	}
	body.Nickname = strings.TrimSpace(body.Nickname)
	if body.Nickname == "" {
		response.BadRequest(c, "昵称不能为空")
		return
	}
	var u model.User
	if err := store.First(&u, middleware.GetUserID(c)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "用户不存在")
			return
		}
		response.ServerError(c, "查询用户失败")
		return
	}
	if err := store.Model(&u).Updates(map[string]any{
		"nickname": body.Nickname,
		"school":   strings.TrimSpace(body.School),
	}).Error; err != nil {
		response.ServerError(c, "保存失败")
		return
	}
	store.First(&u, u.ID)
	response.OK(c, u)
}
