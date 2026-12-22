package config

import (
	"os"
	"strconv"
	"time"
)

// Get 读取环境变量，不存在时返回默认值
func Get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// GetBool 读取布尔环境变量
func GetBool(key string, def bool) bool {
	v := os.Getenv(key)
	switch v {
	case "1", "true", "TRUE", "True":
		return true
	case "0", "false", "FALSE", "False":
		return false
	}
	return def
}

// 公共默认配置
func JWTSecret() string { return Get("JWT_SECRET", "educloud-dev-secret") }

func MySQLDSN() string {
	return Get("MYSQL_DSN", "root:educloud123@tcp(127.0.0.1:3306)/educloud?charset=utf8mb4&parseTime=True&loc=Local")
}

func NATSURL() string { return Get("NATS_URL", "nats://127.0.0.1:4222") }

// RedisAddr Redis 地址（缓存 / 分布式限流 / 账号状态缓存）
func RedisAddr() string { return Get("REDIS_ADDR", "127.0.0.1:6379") }

// CacheTTL 检索缓存（分面/热门）有效期，默认 60 秒
func CacheTTL() time.Duration {
	if v := Get("CACHE_TTL_SECONDS", "60"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return 60 * time.Second
}

func MinioEndpoint() string { return Get("MINIO_ENDPOINT", "127.0.0.1:9000") }

// MinioPublicEndpoint 用于生成预签名 URL（对浏览器可达的地址）
func MinioPublicEndpoint() string {
	if v := os.Getenv("MINIO_PUBLIC_ENDPOINT"); v != "" {
		return v
	}
	return MinioEndpoint()
}

func MinioAccessKey() string { return Get("MINIO_ACCESS_KEY", "minioadmin") }
func MinioSecretKey() string { return Get("MINIO_SECRET_KEY", "minioadmin") }
func MinioBucket() string    { return Get("MINIO_BUCKET", "educloud") }
func MinioUseSSL() bool      { return GetBool("MINIO_USE_SSL", false) }
