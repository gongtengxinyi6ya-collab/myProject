package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"educloud/pkg/cache"
	"educloud/pkg/config"
	"educloud/pkg/db"
	"educloud/pkg/httpserver"
	"educloud/pkg/middleware"
	"educloud/pkg/model"
	"educloud/pkg/mq"
	"educloud/pkg/response"
	"educloud/pkg/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	store  *gorm.DB
	objS   *storage.Storage
	bus    *mq.Client
	cacheC *cache.Client
)

// invalidateSearchCache 资源发布状态或检索相关元数据变化后，主动清除 search 服务的分面/热门缓存
// （search 侧缓存另有 TTL 兜底，此处保证审核通过/下架/编辑/删除后立即可见）
func invalidateSearchCache() {
	if cacheC == nil || !cacheC.Enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := cacheC.Del(ctx, cache.SearchCacheKeys()...); err != nil {
		log.Printf("[resource] invalidate search cache failed: %v", err)
	}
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

	objS, err = storage.New(
		config.MinioEndpoint(), config.MinioPublicEndpoint(),
		config.MinioAccessKey(), config.MinioSecretKey(),
		config.MinioBucket(), config.MinioUseSSL(),
	)
	if err != nil {
		log.Fatalf("storage init failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	for i := 0; i < 10; i++ {
		if err = objS.EnsureBucket(ctx); err == nil {
			break
		}
		log.Printf("[storage] ensure bucket retry %d: %v", i+1, err)
		time.Sleep(2 * time.Second)
	}
	cancel()
	if err != nil {
		log.Printf("[storage] ensure bucket failed (continue): %v", err)
	}

	if c, e := mq.Connect(config.NATSURL()); e != nil {
		log.Printf("[mq] connect failed (continue, publish disabled): %v", e)
	} else {
		bus = c
		defer bus.Close()
	}

	r := gin.New()
	r.Use(gin.Recovery(), middleware.CORS())

	r.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"service": "resource-service", "status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		ctx := c.Request.Context()
		if err := store.WithContext(ctx).Raw("SELECT 1").Error; err != nil {
			response.Fail(c, http.StatusServiceUnavailable, response.CodeServerError, "MySQL 未就绪")
			return
		}
		if err := objS.HealthCheck(ctx); err != nil {
			response.Fail(c, http.StatusServiceUnavailable, response.CodeServerError, "对象存储未就绪")
			return
		}
		response.OK(c, gin.H{"service": "resource-service", "status": "ready"})
	})

	api := r.Group("/api/v1")
	{
		// 公开读取
		api.GET("/resources", middleware.OptionalAuth(secret, userCheck), listResources)
		api.GET("/resources/:id", middleware.OptionalAuth(secret, userCheck), getResource)
		api.GET("/resources/:id/download-url", middleware.OptionalAuth(secret, userCheck), downloadURL)
		api.GET("/resources/:id/preview-url", middleware.OptionalAuth(secret, userCheck), previewURL)
		api.GET("/resources/:id/comments", listComments)

		// 需登录
		auth := api.Group("")
		auth.Use(middleware.Auth(secret, userCheck))
		{
			auth.POST("/resources/upload-url", createUploadURL)
			auth.POST("/resources", createResource)
			auth.PUT("/resources/:id", updateResource)
			auth.DELETE("/resources/:id", deleteResource)
			auth.POST("/resources/:id/favorite", toggleFavorite)
			auth.GET("/my/favorites", myFavorites)
			auth.GET("/my/resources", myResources)
			auth.POST("/resources/:id/comments", addComment)
		}

		// 管理端审核
		admin := api.Group("/admin")
		admin.Use(middleware.Auth(secret, userCheck), middleware.RequireRole(model.RoleAdmin))
		{
			admin.GET("/resources", adminListResources)
			admin.POST("/resources/:id/audit", auditResource)
			admin.GET("/stats", adminStats)
			admin.GET("/audits", adminAudits)
		}
	}

	srv := &http.Server{
		Addr:              ":" + config.Get("PORT", "8082"),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	httpserver.Run(srv, "resource-service")
}

// ---------- 参数与校验工具 ----------

// parseID 解析路径参数 :id 为 uint，非法直接返回 false（避免 GORM 把字符串主键当作 SQL 条件）
func parseID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "资源 ID 无效")
		return 0, false
	}
	return uint(id), true
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

// validObjectKey 校验对象键形制：resources/YYYYMM/{uuid}{ext}，禁止路径穿越
func validObjectKey(key string) bool {
	if len(key) < len("resources/202601/")+36 || len(key) > 255 {
		return false
	}
	if strings.Contains(key, "..") || strings.Contains(key, "\\") || strings.HasPrefix(key, "/") {
		return false
	}
	parts := strings.Split(key, "/")
	if len(parts) != 3 || parts[0] != "resources" {
		return false
	}
	if len(parts[1]) != 6 {
		return false
	}
	for _, ch := range parts[1] {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	name := parts[2]
	if len(name) < 36 {
		return false
	}
	if _, err := uuid.Parse(name[:36]); err != nil {
		return false
	}
	return true
}

const (
	maxFileExt  = 12
	maxFileSize = 512 << 20 // 512 MB（报告中的试用限制，按需调整）
)

func sanitizeExt(ext string) (string, bool) {
	if ext == "" {
		return "", true
	}
	if !strings.HasPrefix(ext, ".") || len(ext) < 2 || len(ext) > maxFileExt {
		return "", false
	}
	for _, ch := range ext[1:] {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			return "", false
		}
	}
	return strings.ToLower(ext), true
}

// ---------- 资源接口 ----------

func createUploadURL(c *gin.Context) {
	var body struct {
		FileName string `json:"file_name" binding:"required,max=255"`
		FileType string `json:"file_type"`
		FileSize int64  `json:"file_size"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if strings.ContainsAny(body.FileName, "/\\") || strings.ContainsAny(body.FileName, "\x00\r\n\t") {
		response.BadRequest(c, "文件名不合法")
		return
	}
	if body.FileSize > maxFileSize {
		response.BadRequest(c, fmt.Sprintf("文件大小超过上限（%d MB）", maxFileSize>>20))
		return
	}
	ext := ""
	if i := lastIndexDot(body.FileName); i >= 0 {
		var ok bool
		ext, ok = sanitizeExt(body.FileName[i:])
		if !ok {
			response.BadRequest(c, "文件扩展名不合法")
			return
		}
	}
	objectKey := fmt.Sprintf("resources/%s/%s%s", time.Now().Format("200601"), uuid.NewString(), ext)
	putURL, err := objS.PresignPut(c.Request.Context(), objectKey, 15*time.Minute)
	if err != nil {
		response.ServerError(c, "生成上传地址失败")
		return
	}
	response.OK(c, gin.H{
		"object_key":   objectKey,
		"upload_url":   putURL,
		"expires_at":   time.Now().Add(15 * time.Minute).Unix(),
		"method":       http.MethodPut,
		"content_type": body.FileType,
	})
}

func lastIndexDot(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '.' {
			return i
		}
		if s[i] == '/' || s[i] == '\\' {
			break
		}
	}
	return -1
}

type resourceCreateReq struct {
	Title       string `json:"title" binding:"required,max=200"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Subject     string `json:"subject"`
	Grade       string `json:"grade"`
	Tags        string `json:"tags"`
	ObjectKey   string `json:"object_key" binding:"required"`
	FileName    string `json:"file_name"`
	FileSize    int64  `json:"file_size"`
	Format      string `json:"format"`
	Duration    int    `json:"duration"`
}

type resourceUpdateReq struct {
	Title       string `json:"title" binding:"required,max=200"`
	Description string `json:"description"`
	Type        string `json:"type" binding:"omitempty,oneof=courseware video audio document other"`
	Subject     string `json:"subject"`
	Grade       string `json:"grade"`
	Tags        string `json:"tags"`
}

func createResource(c *gin.Context) {
	var req resourceCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if !validObjectKey(req.ObjectKey) {
		response.BadRequest(c, "对象键不合法")
		return
	}
	if req.FileSize > maxFileSize {
		response.BadRequest(c, fmt.Sprintf("文件大小超过上限（%d MB）", maxFileSize>>20))
		return
	}
	// 确认对象确实已上传，且大小与声明一致（防止伪造 object_key 指向任意对象）
	info, err := objS.Stat(c.Request.Context(), req.ObjectKey)
	if err != nil {
		response.BadRequest(c, "文件尚未上传或对象不存在")
		return
	}
	if req.FileSize > 0 && info.Size != req.FileSize {
		response.BadRequest(c, "文件大小与已上传对象不一致")
		return
	}
	role := middleware.GetRole(c)
	status := model.StatusPending
	if role == model.RoleAdmin {
		status = model.StatusApproved
	}
	res := model.Resource{
		Title: req.Title, Description: req.Description, Type: req.Type,
		Subject: req.Subject, Grade: req.Grade, Tags: req.Tags,
		OwnerID: middleware.GetUserID(c), OwnerName: middleware.GetUsername(c),
		Status: status, ObjectKey: req.ObjectKey,
		FileName: req.FileName, FileSize: info.Size, Format: req.Format, Duration: req.Duration,
	}
	if res.FileSize == 0 {
		res.FileSize = req.FileSize
	}
	if err := store.Create(&res).Error; err != nil {
		response.ServerError(c, "创建资源失败")
		return
	}
	response.OK(c, res)
}

func listResources(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "12"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 12
	}
	q := store.Model(&model.Resource{}).Where("status = ?", model.StatusApproved)
	if kw := c.Query("q"); kw != "" {
		like := "%" + escapeLike(kw) + "%"
		q = q.Where("title LIKE ? OR description LIKE ? OR tags LIKE ? OR subject LIKE ?", like, like, like, like)
	}
	if t := c.Query("type"); t != "" {
		q = q.Where("type = ?", t)
	}
	if s := c.Query("subject"); s != "" {
		q = q.Where("subject = ?", s)
	}
	if g := c.Query("grade"); g != "" {
		q = q.Where("grade = ?", g)
	}
	if owner := c.Query("owner_id"); owner != "" {
		if oid, err := strconv.ParseUint(owner, 10, 64); err == nil {
			q = q.Where("owner_id = ?", oid)
		} else {
			q = q.Where("owner_id = ?", 0)
		}
	}
	var total int64
	q.Count(&total)
	var items []model.Resource
	q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&items)
	response.OK(c, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

func getResource(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "资源不存在")
		} else {
			response.ServerError(c, "查询资源失败")
		}
		return
	}
	role := middleware.GetRole(c)
	uid := middleware.GetUserID(c)
	if res.Status != model.StatusApproved && role != model.RoleAdmin && uid != res.OwnerID {
		response.Forbidden(c, "资源未通过审核或已下架")
		return
	}
	store.Model(&res).UpdateColumn("view_count", gorm.Expr("view_count + 1"))
	res.ViewCount++
	favorited := false
	if uid != 0 {
		var n int64
		store.Model(&model.Favorite{}).Where("user_id = ? AND resource_id = ?", uid, res.ID).Count(&n)
		favorited = n > 0
	}
	response.OK(c, gin.H{"resource": res, "favorited": favorited})
}

// previewContentTypes 可在线预览的格式 -> MIME 类型（其余格式提示下载）
var previewContentTypes = map[string]string{
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
}

// previewExt 从 format 或 file_name 中解析小写扩展名（含前导点，如 ".pdf"）
func previewExt(format, fileName string) string {
	ext := strings.ToLower(strings.TrimSpace(format))
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if ext == "" {
		if i := lastIndexDot(fileName); i >= 0 {
			ext = strings.ToLower(fileName[i:])
		}
	}
	return ext
}

// previewURL 生成在线预览用的预签名 URL（内联展示，不增加下载计数）：
// 仅对 PDF/图片/音视频等浏览器可直接渲染的格式开放，其他格式返回 400 提示下载。
func previewURL(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "资源不存在")
		} else {
			response.ServerError(c, "查询资源失败")
		}
		return
	}
	role := middleware.GetRole(c)
	if res.Status != model.StatusApproved && role != model.RoleAdmin && middleware.GetUserID(c) != res.OwnerID {
		response.Forbidden(c, "资源未通过审核或已下架")
		return
	}
	if res.ObjectKey == "" || res.ObjectKey == "null" {
		response.NotFound(c, "资源文件不存在")
		return
	}
	ct, ok := previewContentTypes[previewExt(res.Format, res.FileName)]
	if !ok {
		response.BadRequest(c, "该格式暂不支持在线预览，请下载后查看")
		return
	}
	u, err := objS.PresignGetInline(c.Request.Context(), res.ObjectKey, ct, res.FileName, 10*time.Minute)
	if err != nil {
		response.ServerError(c, "生成预览地址失败")
		return
	}
	response.OK(c, gin.H{
		"preview_url":  u,
		"content_type": ct,
		"expires_at":   time.Now().Add(10 * time.Minute).Unix(),
	})
}

func downloadURL(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "资源不存在")
		} else {
			response.ServerError(c, "查询资源失败")
		}
		return
	}
	role := middleware.GetRole(c)
	if res.Status != model.StatusApproved && role != model.RoleAdmin && middleware.GetUserID(c) != res.OwnerID {
		response.Forbidden(c, "资源未通过审核或已下架")
		return
	}
	if res.ObjectKey == "" || res.ObjectKey == "null" {
		response.NotFound(c, "资源文件不存在")
		return
	}
	u, err := objS.PresignGet(c.Request.Context(), res.ObjectKey, 10*time.Minute)
	if err != nil {
		response.ServerError(c, "生成下载地址失败")
		return
	}
	store.Model(&res).UpdateColumn("download_count", gorm.Expr("download_count + 1"))
	response.OK(c, gin.H{"download_url": u, "file_name": res.FileName, "expires_at": time.Now().Add(10 * time.Minute).Unix()})
}

func updateResource(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, id).Error; err != nil {
		response.NotFound(c, "资源不存在")
		return
	}
	if res.OwnerID != middleware.GetUserID(c) && middleware.GetRole(c) != model.RoleAdmin {
		response.Forbidden(c, "无权操作")
		return
	}
	var req resourceUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	updates := map[string]any{
		"title": req.Title, "description": req.Description, "type": req.Type,
		"subject": req.Subject, "grade": req.Grade, "tags": req.Tags,
	}
	if err := store.Model(&res).Updates(updates).Error; err != nil {
		response.ServerError(c, "保存失败")
		return
	}
	if res.Status == model.StatusApproved {
		invalidateSearchCache()
	}
	store.First(&res, res.ID)
	response.OK(c, res)
}

func deleteResource(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, id).Error; err != nil {
		response.NotFound(c, "资源不存在")
		return
	}
	if res.OwnerID != middleware.GetUserID(c) && middleware.GetRole(c) != model.RoleAdmin {
		response.Forbidden(c, "无权操作")
		return
	}
	err := store.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("resource_id = ?", res.ID).Delete(&model.Favorite{}).Error; err != nil {
			return err
		}
		if err := tx.Where("resource_id = ?", res.ID).Delete(&model.Comment{}).Error; err != nil {
			return err
		}
		return tx.Delete(&res).Error
	})
	if err != nil {
		response.ServerError(c, "删除失败")
		return
	}
	if res.Status == model.StatusApproved {
		invalidateSearchCache()
	}
	// 删除对象存储中的文件（失败仅记录，不阻断接口）
	if res.ObjectKey != "" && res.ObjectKey != "null" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := objS.Remove(ctx, res.ObjectKey); err != nil {
			log.Printf("[resource] remove object %s failed: %v", res.ObjectKey, err)
		}
		cancel()
	}
	response.OK(c, gin.H{"deleted": res.ID})
}

func toggleFavorite(c *gin.Context) {
	rid, ok := parseID(c)
	if !ok {
		return
	}
	uid := middleware.GetUserID(c)
	var res model.Resource
	if err := store.First(&res, rid).Error; err != nil {
		response.NotFound(c, "资源不存在")
		return
	}
	var fav model.Favorite
	err := store.Where("user_id = ? AND resource_id = ?", uid, rid).First(&fav).Error
	if err == nil {
		if err := store.Delete(&fav).Error; err != nil {
			response.ServerError(c, "操作失败")
			return
		}
		response.OK(c, gin.H{"favorited": false})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		response.ServerError(c, "操作失败")
		return
	}
	fav = model.Favorite{UserID: uid, ResourceID: rid}
	if err := store.Create(&fav).Error; err != nil {
		// 并发切换时可能触发唯一索引冲突，重新读取当前状态
		var exist model.Favorite
		if e := store.Where("user_id = ? AND resource_id = ?", uid, rid).First(&exist).Error; e == nil {
			response.OK(c, gin.H{"favorited": true})
			return
		}
		response.ServerError(c, "收藏失败")
		return
	}
	response.OK(c, gin.H{"favorited": true})
}

func myFavorites(c *gin.Context) {
	uid := middleware.GetUserID(c)
	var favs []model.Favorite
	store.Where("user_id = ?", uid).Order("id desc").Find(&favs)
	ids := make([]uint, 0, len(favs))
	for _, f := range favs {
		ids = append(ids, f.ResourceID)
	}
	var items []model.Resource
	if len(ids) > 0 {
		store.Where("id IN ?", ids).Order("id desc").Find(&items)
	}
	response.OK(c, gin.H{"items": items, "total": len(items)})
}

func myResources(c *gin.Context) {
	uid := middleware.GetUserID(c)
	var items []model.Resource
	store.Where("owner_id = ?", uid).Order("id desc").Find(&items)
	response.OK(c, gin.H{"items": items, "total": len(items)})
}

func listComments(c *gin.Context) {
	rid, ok := parseID(c)
	if !ok {
		return
	}
	var items []model.Comment
	store.Where("resource_id = ?", rid).Order("id desc").Limit(100).Find(&items)
	response.OK(c, gin.H{"items": items, "total": len(items)})
}

func addComment(c *gin.Context) {
	var body struct {
		Content string `json:"content" binding:"required,max=1000"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "评论内容不能为空且不超过1000字")
		return
	}
	rid, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, rid).Error; err != nil {
		response.NotFound(c, "资源不存在")
		return
	}
	if res.Status != model.StatusApproved {
		response.Forbidden(c, "资源未通过审核或已下架，暂不能评论")
		return
	}
	cm := model.Comment{
		ResourceID: rid, UserID: middleware.GetUserID(c),
		Username: middleware.GetUsername(c), Content: body.Content,
	}
	if err := store.Create(&cm).Error; err != nil {
		response.ServerError(c, "评论失败")
		return
	}
	response.OK(c, cm)
}

func adminListResources(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	q := store.Model(&model.Resource{})
	if st := c.Query("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	if kw := c.Query("q"); kw != "" {
		like := "%" + escapeLike(kw) + "%"
		q = q.Where("title LIKE ? OR owner_name LIKE ?", like, like)
	}
	var total int64
	q.Count(&total)
	var items []model.Resource
	q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&items)
	response.OK(c, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// adminStats 管理后台监控看板：资源/用户状态分布与访问统计
func adminStats(c *gin.Context) {
	type kv struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	statusRows := func() []kv {
		var out []kv
		store.Model(&model.Resource{}).
			Select("status as `key`, count(*) as count").Group("status").Scan(&out)
		return out
	}
	roleRows := func() []kv {
		var out []kv
		store.Model(&model.User{}).
			Select("role as `key`, count(*) as count").Group("role").Scan(&out)
		return out
	}
	var totals struct {
		Resources int64 `json:"resources"`
		Views     int64 `json:"views"`
		Downloads int64 `json:"downloads"`
		Comments  int64 `json:"comments"`
		Favorites int64 `json:"favorites"`
	}
	store.Model(&model.Resource{}).Count(&totals.Resources)
	store.Model(&model.Resource{}).Select("COALESCE(SUM(view_count),0)").Scan(&totals.Views)
	store.Model(&model.Resource{}).Select("COALESCE(SUM(download_count),0)").Scan(&totals.Downloads)
	store.Model(&model.Comment{}).Count(&totals.Comments)
	store.Model(&model.Favorite{}).Count(&totals.Favorites)

	var top []model.Resource
	store.Where("status = ?", model.StatusApproved).
		Order("view_count desc, download_count desc, id desc").Limit(5).Find(&top)

	// 近 7 天新增资源趋势
	type dayRow struct {
		Day   string `json:"day"`
		Count int64  `json:"count"`
	}
	var trend []dayRow
	store.Model(&model.Resource{}).
		Select("DATE_FORMAT(created_at, '%Y-%m-%d') as day, count(*) as count").
		Where("created_at >= DATE_SUB(CURDATE(), INTERVAL 6 DAY)").
		Group("day").Order("day").Scan(&trend)

	response.OK(c, gin.H{
		"resource_status": statusRows(),
		"user_roles":      roleRows(),
		"totals":          totals,
		"top_resources":   top,
		"trend":           trend,
	})
}

// adminAudits 审核记录（含资源标题与管理员信息）
func adminAudits(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	var total int64
	store.Model(&model.AuditLog{}).Count(&total)
	var logs []model.AuditLog
	store.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&logs)

	ids := make([]uint, 0, len(logs))
	for _, l := range logs {
		ids = append(ids, l.ResourceID)
	}
	titleMap := map[uint]string{}
	if len(ids) > 0 {
		var rs []model.Resource
		store.Select("id", "title").Where("id IN ?", ids).Find(&rs)
		for _, r := range rs {
			titleMap[r.ID] = r.Title
		}
	}
	type item struct {
		model.AuditLog
		ResourceTitle string `json:"resource_title"`
	}
	items := make([]item, 0, len(logs))
	for _, l := range logs {
		items = append(items, item{AuditLog: l, ResourceTitle: titleMap[l.ResourceID]})
	}
	response.OK(c, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// auditTransitions 允许的审核动作 -> (前置状态集合, 目标状态)
var auditTransitions = map[string]struct {
	from []string
	to   string
}{
	"approve": {from: []string{model.StatusPending, model.StatusRejected, model.StatusOffline}, to: model.StatusApproved},
	"reject":  {from: []string{model.StatusPending}, to: model.StatusRejected},
	"offline": {from: []string{model.StatusApproved}, to: model.StatusOffline},
}

// auditAllowed 判断当前状态是否允许执行指定审核动作（动作本身是否存在由调用方先校验）
func auditAllowed(status, action string) bool {
	tr, ok := auditTransitions[action]
	if !ok {
		return false
	}
	for _, from := range tr.from {
		if status == from {
			return true
		}
	}
	return false
}

func auditResource(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var res model.Resource
	if err := store.First(&res, id).Error; err != nil {
		response.NotFound(c, "资源不存在")
		return
	}
	var body struct {
		Action string `json:"action" binding:"required"` // approve / reject / offline
		Reason string `json:"reason" binding:"max=255"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	tr, exists := auditTransitions[body.Action]
	if !exists {
		response.BadRequest(c, "action 必须为 approve / reject / offline")
		return
	}
	if (body.Action == "reject" || body.Action == "offline") && strings.TrimSpace(body.Reason) == "" {
		response.BadRequest(c, "驳回或下架必须填写原因")
		return
	}
	if !auditAllowed(res.Status, body.Action) {
		response.BadRequest(c, fmt.Sprintf("当前状态（%s）不允许执行 %s 操作", res.Status, body.Action))
		return
	}
	if err := store.Model(&res).Update("status", tr.to).Error; err != nil {
		response.ServerError(c, "审核失败")
		return
	}
	if err := store.Create(&model.AuditLog{
		ResourceID: res.ID, AdminID: middleware.GetUserID(c),
		Action: body.Action, Reason: body.Reason,
	}).Error; err != nil {
		log.Printf("[resource] write audit log failed: %v", err)
	}
	invalidateSearchCache()
	// 发布审核事件（异步通知资源所有者）
	event := map[string]any{
		"resource_id": res.ID, "title": res.Title, "owner_id": res.OwnerID,
		"status": tr.to, "action": body.Action, "reason": body.Reason,
	}
	if b, e := json.Marshal(event); e == nil && bus != nil {
		if err := bus.Publish(mq.SubjectResourceAudited, b); err != nil {
			log.Printf("[mq] publish audit event failed: %v", err)
		}
	}
	res.Status = tr.to
	response.OK(c, res)
}
