package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"educloud/pkg/cache"
	"educloud/pkg/config"
	"educloud/pkg/db"
	"educloud/pkg/httpserver"
	"educloud/pkg/middleware"
	"educloud/pkg/model"
	"educloud/pkg/mq"
	"educloud/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/nats-io/nats.go"
	"gorm.io/gorm"
)

var store *gorm.DB

// notificationQueue 队列组名：同一队列组的多个副本中，每条消息只会投递给其中一个实例，避免重复通知
const notificationQueue = "notification-workers"

func main() {
	gin.SetMode(gin.ReleaseMode)
	secret := config.JWTSecret()
	var err error
	store, err = db.Init(config.MySQLDSN())
	if err != nil {
		log.Fatalf("db init failed: %v", err)
	}
	cacheC := cache.Init(config.RedisAddr())
	defer cacheC.Close()
	userCheck := middleware.CachedUserChecker(store, cacheC)

	// 订阅资源审核事件，写入站内信通知（队列组订阅避免多副本重复消费）
	if bus, err := mq.Connect(config.NATSURL()); err != nil {
		log.Printf("[mq] connect failed (notifications may not be created): %v", err)
	} else {
		defer bus.Close()
		if _, err := bus.QueueSubscribe(mq.SubjectResourceAudited, notificationQueue, func(m *nats.Msg) {
			handleAuditEvent(m.Data)
		}); err != nil {
			log.Printf("[mq] subscribe failed: %v", err)
		} else {
			log.Printf("[mq] queue-subscribed to %s (queue=%s)", mq.SubjectResourceAudited, notificationQueue)
		}
	}

	r := gin.New()
	r.Use(gin.Recovery(), middleware.CORS())

	r.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"service": "notification-service", "status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		if err := store.WithContext(c.Request.Context()).Raw("SELECT 1").Error; err != nil {
			response.Fail(c, http.StatusServiceUnavailable, response.CodeServerError, "MySQL 未就绪")
			return
		}
		response.OK(c, gin.H{"service": "notification-service", "status": "ready"})
	})

	api := r.Group("/api/v1/notifications")
	api.Use(middleware.Auth(secret, userCheck))
	{
		api.GET("", listNotifications)
		api.GET("/unread-count", unreadCount)
		api.POST("/:id/read", markRead)
		api.POST("/read-all", markAllRead)
	}

	srv := &http.Server{
		Addr:              ":" + config.Get("PORT", "8084"),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	httpserver.Run(srv, "notification-service")
}

type auditEvent struct {
	ResourceID uint   `json:"resource_id"`
	Title      string `json:"title"`
	OwnerID    uint   `json:"owner_id"`
	Status     string `json:"status"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
}

func handleAuditEvent(data []byte) {
	var ev auditEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		log.Printf("[notify] bad audit event: %v", err)
		return
	}
	if ev.OwnerID == 0 {
		return
	}
	var title, content string
	switch ev.Action {
	case "approve":
		title = "资源审核通过"
		content = fmt.Sprintf("您的资源《%s》已通过审核并发布。", ev.Title)
	case "reject":
		title = "资源审核被驳回"
		content = fmt.Sprintf("您的资源《%s》未通过审核。原因：%s", ev.Title, ev.Reason)
	case "offline":
		title = "资源已下架"
		content = fmt.Sprintf("您的资源《%s》已被下架。原因：%s", ev.Title, ev.Reason)
	default:
		return
	}
	n := model.Notification{
		UserID: ev.OwnerID, Title: title, Content: content,
		Type: "audit", Read: false,
	}
	if err := store.Create(&n).Error; err != nil {
		log.Printf("[notify] save notification failed: %v", err)
	}
	log.Printf("[notify] user=%d %s: %s", n.UserID, title, ev.Title)
}

func listNotifications(c *gin.Context) {
	uid := middleware.GetUserID(c)
	var items []model.Notification
	store.Where("user_id = ?", uid).Order("id desc").Limit(100).Find(&items)
	response.OK(c, gin.H{"items": items, "total": len(items)})
}

func unreadCount(c *gin.Context) {
	var n int64
	store.Model(&model.Notification{}).
		Where("user_id = ? AND `read` = ?", middleware.GetUserID(c), false).
		Count(&n)
	response.OK(c, gin.H{"count": n})
}

func markRead(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "通知 ID 无效")
		return
	}
	var item model.Notification
	if err := store.Where("id = ? AND user_id = ?", uint(id), middleware.GetUserID(c)).
		First(&item).Error; err != nil {
		response.NotFound(c, "通知不存在")
		return
	}
	store.Model(&item).Update("read", true)
	response.OK(c, gin.H{"read": true})
}

func markAllRead(c *gin.Context) {
	store.Model(&model.Notification{}).
		Where("user_id = ? AND `read` = ?", middleware.GetUserID(c), false).
		Update("read", true)
	response.OK(c, gin.H{"read": true})
}
