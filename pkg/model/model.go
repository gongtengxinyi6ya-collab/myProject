package model

import "time"

// 用户角色
const (
	RoleStudent = "student"
	RoleTeacher = "teacher"
	RoleAdmin   = "admin"
)

// 资源状态
const (
	StatusPending  = "pending"  // 待审核
	StatusApproved = "approved" // 已通过
	StatusRejected = "rejected" // 已驳回
	StatusOffline  = "offline"  // 已下架
)

// 用户状态
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"size:64;uniqueIndex;not null" json:"username"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	Nickname     string    `gorm:"size:64" json:"nickname"`
	Role         string    `gorm:"size:16;default:student;index" json:"role"`
	School       string    `gorm:"size:128" json:"school"`
	Status       string    `gorm:"size:16;default:active" json:"status"`
	TokenVersion int       `gorm:"default:0" json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type Resource struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Title         string    `gorm:"size:200;not null" json:"title"`
	Description   string    `gorm:"type:text" json:"description"`
	Type          string    `gorm:"size:32;index" json:"type"`
	Subject       string    `gorm:"size:64;index" json:"subject"`
	Grade         string    `gorm:"size:32" json:"grade"`
	Tags          string    `gorm:"size:255" json:"tags"`
	OwnerID       uint      `gorm:"index" json:"owner_id"`
	OwnerName     string    `gorm:"size:64" json:"owner_name"`
	Status        string    `gorm:"size:16;default:pending;index" json:"status"`
	ObjectKey     string    `gorm:"size:255" json:"-"`
	CoverKey      string    `gorm:"size:255" json:"-"`
	FileName      string    `gorm:"size:255" json:"file_name"`
	FileSize      int64     `json:"file_size"`
	Format        string    `gorm:"size:32" json:"format"`
	Duration      int       `json:"duration"`
	DownloadCount int       `gorm:"default:0" json:"download_count"`
	ViewCount     int       `gorm:"default:0" json:"view_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Favorite struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	UserID     uint      `gorm:"uniqueIndex:idx_user_resource;not null" json:"user_id"`
	ResourceID uint      `gorm:"uniqueIndex:idx_user_resource;not null" json:"resource_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type Comment struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ResourceID uint      `gorm:"index;not null" json:"resource_id"`
	UserID     uint      `json:"user_id"`
	Username   string    `gorm:"size:64" json:"username"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

type Notification struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index;not null" json:"user_id"`
	Title     string    `gorm:"size:200" json:"title"`
	Content   string    `gorm:"type:text" json:"content"`
	Type      string    `gorm:"size:32;index" json:"type"`
	Read      bool      `gorm:"default:false;index" json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ResourceID uint      `gorm:"index" json:"resource_id"`
	AdminID    uint      `json:"admin_id"`
	Action     string    `gorm:"size:32" json:"action"`
	Reason     string    `gorm:"size:255" json:"reason"`
	CreatedAt  time.Time `json:"created_at"`
}
