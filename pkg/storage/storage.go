package storage

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Storage 对象存储（MinIO / S3 兼容）
type Storage struct {
	client *minio.Client // 服务端内部读写
	public *minio.Client // 生成对浏览器可达的预签名 URL
	bucket string
}

func New(endpoint, publicEndpoint, ak, sk, bucket string, useSSL bool) (*Storage, error) {
	opts := func(ep string) (*minio.Client, error) {
		return minio.New(ep, &minio.Options{
			Creds:  credentials.NewStaticV4(ak, sk, ""),
			Secure: useSSL,
			// 显式指定 Region，避免 minio-go 为确定签名 region 而访问端点的查询接口；
			// 在容器/集群里 publicEndpoint 可能不在服务侧网络内（如宿主机 IP），
			// 不设置时预签名会因探测失败报错。
			Region: "us-east-1",
		})
	}
	c, err := opts(endpoint)
	if err != nil {
		return nil, err
	}
	pub := c
	if publicEndpoint != "" && publicEndpoint != endpoint {
		pub, err = opts(publicEndpoint)
		if err != nil {
			return nil, err
		}
	}
	return &Storage{client: c, public: pub, bucket: bucket}, nil
}

// EnsureBucket 确保桶存在
func (s *Storage) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !exists {
		return s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{})
	}
	return nil
}

// HealthCheck 检查对象存储是否可用（供 readiness 探针）
func (s *Storage) HealthCheck(ctx context.Context) error {
	_, err := s.client.BucketExists(ctx, s.bucket)
	return err
}

// Stat 查询对象元信息（用于确认文件确实已上传及大小）
func (s *Storage) Stat(ctx context.Context, objectKey string) (minio.ObjectInfo, error) {
	if objectKey == "" {
		return minio.ObjectInfo{}, errors.New("empty object key")
	}
	info, err := s.client.StatObject(ctx, s.bucket, objectKey, minio.StatObjectOptions{})
	if err != nil {
		return minio.ObjectInfo{}, err
	}
	return info, nil
}

// Remove 删除对象（资源删除时清理存储，避免孤儿对象）
func (s *Storage) Remove(ctx context.Context, objectKey string) error {
	if objectKey == "" {
		return nil
	}
	return s.client.RemoveObject(ctx, s.bucket, objectKey, minio.RemoveObjectOptions{})
}

// PresignPut 生成预签名上传 URL（浏览器直传对象存储）
func (s *Storage) PresignPut(ctx context.Context, objectKey string, expiry time.Duration) (string, error) {
	u, err := s.public.PresignedPutObject(ctx, s.bucket, objectKey, expiry)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// PresignGet 生成预签名下载 URL（Content-Disposition: attachment 由浏览器另存）
func (s *Storage) PresignGet(ctx context.Context, objectKey string, expiry time.Duration) (string, error) {
	u, err := s.public.PresignedGetObject(ctx, s.bucket, objectKey, expiry, url.Values{})
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// PresignGetInline 生成用于在线预览的预签名 URL：通过 S3 的 response-content-* 查询参数
// 让浏览器按指定 MIME 类型内联展示（PDF/图片/音视频）而不是触发下载。
func (s *Storage) PresignGetInline(ctx context.Context, objectKey, contentType, filename string, expiry time.Duration) (string, error) {
	params := url.Values{}
	if contentType != "" {
		params.Set("response-content-type", contentType)
	}
	// inline 展示：文件名做保守转义（仅保留 ASCII 可见字符，避免引号/换行注入响应头）
	safe := sanitizeHeaderFilename(filename)
	disp := "inline"
	if safe != "" {
		disp = `inline; filename="` + safe + `"`
	}
	params.Set("response-content-disposition", disp)
	u, err := s.public.PresignedGetObject(ctx, s.bucket, objectKey, expiry, params)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func sanitizeHeaderFilename(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if r >= 0x20 && r < 0x7f && r != '"' && r != '\\' && r != ';' {
			out = append(out, r)
		}
	}
	return string(out)
}
