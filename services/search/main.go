package main

import (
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
	"educloud/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	store    *gorm.DB
	cacheC   *cache.Client
	cacheTTL time.Duration
)

// hotCacheLimit 热门缓存固定缓存前 50 条，请求时按 limit 截取（避免不同 limit 产生多份缓存）
const hotCacheLimit = 50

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
	cacheTTL = config.CacheTTL()
	userCheck := middleware.CachedUserChecker(store, cacheC)

	r := gin.New()
	r.Use(gin.Recovery(), middleware.CORS())

	r.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"service": "search-service", "status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		if err := store.WithContext(c.Request.Context()).Raw("SELECT 1").Error; err != nil {
			response.Fail(c, http.StatusServiceUnavailable, response.CodeServerError, "MySQL 未就绪")
			return
		}
		response.OK(c, gin.H{"service": "search-service", "status": "ready"})
	})

	api := r.Group("/api/v1/search")
	api.Use(middleware.OptionalAuth(secret, userCheck))
	{
		api.GET("/resources", searchResources)
		api.GET("/hot", hotResources)
		api.GET("/facets", facets)
	}

	srv := &http.Server{
		Addr:              ":" + config.Get("PORT", "8083"),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	httpserver.Run(srv, "search-service")
}

// escapeLike 转义 LIKE 通配符，避免用户输入 % / _ 变成通配查询
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

// searchResources 支持关键字 + 多条件过滤 + 排序的检索
func searchResources(c *gin.Context) {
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
		q = q.Where(
			"title LIKE ? OR description LIKE ? OR tags LIKE ? OR subject LIKE ? OR owner_name LIKE ?",
			like, like, like, like, like,
		)
	}
	for _, f := range []string{"type", "subject", "grade"} {
		if v := c.Query(f); v != "" {
			q = q.Where(f+" = ?", v)
		}
	}

	sortField := "id desc"
	switch c.DefaultQuery("sort", "newest") {
	case "hot":
		sortField = "view_count desc, download_count desc, id desc"
	case "download":
		sortField = "download_count desc, id desc"
	case "newest":
		sortField = "id desc"
	}

	var total int64
	q.Count(&total)
	var items []model.Resource
	q.Order(sortField).Offset((page - 1) * size).Limit(size).Find(&items)
	response.OK(c, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

func hotResources(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "8"))
	if limit < 1 || limit > 50 {
		limit = 8
	}
	ctx := c.Request.Context()
	var cached []model.Resource
	if !cacheC.GetJSON(ctx, cache.KeyHot(), &cached) {
		store.Where("status = ?", model.StatusApproved).
			Order("view_count desc, download_count desc, id desc").
			Limit(hotCacheLimit).Find(&cached)
		cacheC.SetJSON(ctx, cache.KeyHot(), cached, cacheTTL)
	}
	items := cached
	if len(items) > limit {
		items = items[:limit]
	}
	if items == nil {
		items = []model.Resource{}
	}
	response.OK(c, gin.H{"items": items, "total": len(items)})
}

// facets 分面统计，用于前端筛选器
func facets(c *gin.Context) {
	type row struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	type facetsData struct {
		Types    []row `json:"types"`
		Subjects []row `json:"subjects"`
		Grades   []row `json:"grades"`
	}
	ctx := c.Request.Context()
	var data facetsData
	if !cacheC.GetJSON(ctx, cache.KeyFacets(), &data) {
		agg := func(col string) []row {
			var out []row
			store.Model(&model.Resource{}).
				Select(col+" as `key`, count(*) as count").
				Where("status = ? AND "+col+" != ''", model.StatusApproved).
				Group(col).Order("count desc").Limit(20).Scan(&out)
			if out == nil {
				out = []row{}
			}
			return out
		}
		data = facetsData{
			Types:    agg("type"),
			Subjects: agg("subject"),
			Grades:   agg("grade"),
		}
		cacheC.SetJSON(ctx, cache.KeyFacets(), data, cacheTTL)
	}
	response.OK(c, gin.H{
		"types":    data.Types,
		"subjects": data.Subjects,
		"grades":   data.Grades,
	})
}
