// Package entities chứa các domain entities cho user management và authorization
package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User - Domain entity đại diện cho user trong hệ thống
// Chứa thông tin xác thực, profile và liên kết với role để xác định quyền hạn
type User struct {
	ID        uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`             // Unique identifier
	Username  string         `gorm:"uniqueIndex;not null" json:"username" validate:"required,min=3,max=50"` // Username duy nhất (3-50 chars)
	Email     string         `gorm:"uniqueIndex;not null" json:"email" validate:"required,email"`           // Email duy nhất và valid
	Password  string         `gorm:"column:password_hash;not null" json:"-"`                                // Password đã được hash (không expose qua JSON)
	FullName  string         `gorm:"not null" json:"full_name" validate:"required,min=2,max=100"`           // Họ tên đầy đủ (2-100 chars)
	IsActive  bool           `gorm:"default:true" json:"is_active"`                                         // Trạng thái active của account
	RoleID    uuid.UUID      `gorm:"type:uuid;not null" json:"role_id"`                                     // Foreign key liên kết với Role
	Role      Role           `gorm:"foreignKey:RoleID" json:"role,omitempty"`                               // Role information (eager loading)
	CreatedAt time.Time      `json:"created_at"`                                                            // Thời gian tạo account
	UpdatedAt time.Time      `json:"updated_at"`                                                            // Thời gian cập nhật cuối cùng
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`                                                        // Soft delete support
}

// Role - Domain entity đại diện cho role trong RBAC system
// Role là tập hợp các permissions, xác định quyền hạn của user trong hệ thống
type Role struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`         // Unique identifier
	Name        string         `gorm:"uniqueIndex;not null" json:"name" validate:"required,min=2,max=50"` // Tên role duy nhất (2-50 chars)
	Description string         `json:"description"`                                                       // Mô tả role (optional)
	IsActive    bool           `gorm:"default:true" json:"is_active"`                                     // Trạng thái active của role
	Permissions []Permission   `gorm:"many2many:role_permissions;" json:"permissions,omitempty"`          // Danh sách permissions được gán
	CreatedAt   time.Time      `json:"created_at"`                                                        // Thời gian tạo role
	UpdatedAt   time.Time      `json:"updated_at"`                                                        // Thời gian cập nhật cuối cùng
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`                                                    // Soft delete support
}

// Permission - Domain entity đại diện cho permission trong RBAC system
// Permission xác định hành động cụ thể mà user có thể thực hiện trên một resource
type Permission struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`          // Unique identifier
	Name        string         `gorm:"uniqueIndex;not null" json:"name" validate:"required,min=2,max=100"` // Tên permission duy nhất (2-100 chars)
	Resource    string         `gorm:"not null" json:"resource" validate:"required"`                       // Tên resource (jobs, users, roles, etc.)
	Action      string         `gorm:"not null" json:"action" validate:"required"`                         // Hành động (create, read, update, delete, etc.)
	Description string         `json:"description"`                                                        // Mô tả permission (optional)
	CreatedAt   time.Time      `json:"created_at"`                                                         // Thời gian tạo permission
	UpdatedAt   time.Time      `json:"updated_at"`                                                         // Thời gian cập nhật cuối cùng
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`                                                     // Soft delete support
}

// RolePermission - Junction table entity cho many-to-many relationship
// Liên kết giữa Role và Permission với explicit mapping để quản lý permissions của role
type RolePermission struct {
	ID           uuid.UUID  `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"` // Primary key cho junction table
	RoleID       uuid.UUID  `gorm:"type:uuid;not null" json:"role_id"`                         // Foreign key liên kết với Role
	PermissionID uuid.UUID  `gorm:"type:uuid;not null" json:"permission_id"`                   // Foreign key liên kết với Permission
	Role         Role       `gorm:"foreignKey:RoleID" json:"role,omitempty"`                   // Role reference (lazy loading)
	Permission   Permission `gorm:"foreignKey:PermissionID" json:"permission,omitempty"`       // Permission reference (lazy loading)
	CreatedAt    time.Time  `json:"created_at"`                                                // Thời gian gán permission cho role
}
