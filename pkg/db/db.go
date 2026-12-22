package db

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"educloud/pkg/model"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 连接池默认参数：单 Pod 最多 10 个连接（5 个服务 × HPA 上限副本数不会打满 MySQL 默认 max_connections=151）
const (
	maxOpenConns    = 10
	maxIdleConns    = 5
	connMaxLifetime = 30 * time.Minute
	connMaxIdleTime = 5 * time.Minute
)

// Init 连接 MySQL（带重试）并自动迁移表结构
func Init(dsn string) (*gorm.DB, error) {
	var g *gorm.DB
	var err error
	connected := false
	for i := 0; i < 15 && !connected; i++ {
		var sqlDB *sql.DB
		g, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Warn),
		})
		if err == nil {
			if sqlDB, err = g.DB(); err == nil {
				sqlDB.SetMaxOpenConns(maxOpenConns)
				sqlDB.SetMaxIdleConns(maxIdleConns)
				sqlDB.SetConnMaxLifetime(connMaxLifetime)
				sqlDB.SetConnMaxIdleTime(connMaxIdleTime)
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				err = sqlDB.PingContext(ctx)
				cancel()
				if err == nil {
					connected = true
					break
				}
			}
		}
		log.Printf("[db] retry %d/15: %v", i+1, err)
		time.Sleep(2 * time.Second)
	}
	if !connected || err != nil || g == nil {
		if err == nil {
			err = errors.New("db init: unable to connect")
		}
		return nil, err
	}
	if err := migrate(g); err != nil {
		// 竞态兜底：等待其他服务完成迁移后重试一次
		log.Printf("[db] migrate retry after race: %v", err)
		time.Sleep(2 * time.Second)
		if err2 := migrate(g); err2 != nil {
			return nil, err2
		}
	}
	return g, nil
}

// migrate 使用 MySQL 咨询锁串行化多服务并发的 AutoMigrate，避免并发建表冲突
func migrate(g *gorm.DB) error {
	sqlDB, err := g.DB()
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	// GET_LOCK 返回 1 表示成功获得锁，0 表示等待 60s 超时，NULL 表示出错
	var gotLock *int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK('educloud_schema_migrate', 60)").Scan(&gotLock); err != nil {
		return err
	}
	if gotLock == nil || *gotLock != 1 {
		return errors.New("db migrate: failed to acquire GET_LOCK('educloud_schema_migrate')")
	}
	defer conn.ExecContext(ctx, "SELECT RELEASE_LOCK('educloud_schema_migrate')")

	return g.AutoMigrate(
		&model.User{}, &model.Resource{}, &model.Favorite{},
		&model.Comment{}, &model.Notification{}, &model.AuditLog{},
	)
}
