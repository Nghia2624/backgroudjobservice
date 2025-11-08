// Package repositories chứa các interface definitions cho user management và RBAC
package repositories

import (
	"context"

	"background-job-service/internal/domain/entities"

	"github.com/google/uuid"
)

// UserRepository - Interface định nghĩa các operations cho user data access
// Cung cấp các method CRUD và authentication support cho users
type UserRepository interface {
	// Create - Tạo user mới với password đã được hash
	Create(ctx context.Context, user *entities.User) error

	// GetByID - Lấy user theo ID với eager loading role information
	GetByID(ctx context.Context, id uuid.UUID) (*entities.User, error)

	// GetByUsername - Lấy user theo username để authentication
	GetByUsername(ctx context.Context, username string) (*entities.User, error)

	// GetByEmail - Lấy user theo email để validation và recovery
	GetByEmail(ctx context.Context, email string) (*entities.User, error)

	// Update - Cập nhật thông tin user
	Update(ctx context.Context, user *entities.User) error

	// Delete - Xóa user (soft delete)
	Delete(ctx context.Context, id uuid.UUID) error

	// List - Lấy danh sách users với pagination
	List(ctx context.Context, limit, offset int) ([]*entities.User, int64, error)

	// Search - Tìm kiếm users theo username hoặc email
	Search(ctx context.Context, search string, limit, offset int) ([]*entities.User, int64, error)
}

// RoleRepository - Interface định nghĩa các operations cho role management trong RBAC
// Cung cấp các method để quản lý roles và permissions assignment
type RoleRepository interface {
	// Create - Tạo role mới
	Create(ctx context.Context, role *entities.Role) error

	// GetByID - Lấy role theo ID với permissions information
	GetByID(ctx context.Context, id uuid.UUID) (*entities.Role, error)

	// GetByName - Lấy role theo tên
	GetByName(ctx context.Context, name string) (*entities.Role, error)

	// Update - Cập nhật thông tin role
	Update(ctx context.Context, role *entities.Role) error

	// Delete - Xóa role (soft delete)
	Delete(ctx context.Context, id uuid.UUID) error

	// List - Lấy danh sách tất cả roles
	List(ctx context.Context) ([]*entities.Role, error)

	// GetRolePermissions - Lấy danh sách permissions của role cụ thể
	GetRolePermissions(ctx context.Context, roleID uuid.UUID) ([]*entities.Permission, error)

	// AssignPermission - Gán permission cho role
	AssignPermission(ctx context.Context, roleID, permissionID uuid.UUID) error

	// RemovePermission - Xóa permission khỏi role
	RemovePermission(ctx context.Context, roleID, permissionID uuid.UUID) error
}

// PermissionRepository - Interface định nghĩa các operations cho permission management
// Cung cấp các method để quản lý permissions trong RBAC system
type PermissionRepository interface {
	// Create - Tạo permission mới
	Create(ctx context.Context, permission *entities.Permission) error

	// GetByID - Lấy permission theo ID
	GetByID(ctx context.Context, id uuid.UUID) (*entities.Permission, error)

	// GetByName - Lấy permission theo tên
	GetByName(ctx context.Context, name string) (*entities.Permission, error)

	// Update - Cập nhật thông tin permission
	Update(ctx context.Context, permission *entities.Permission) error

	// Delete - Xóa permission
	Delete(ctx context.Context, id uuid.UUID) error

	// List - Lấy danh sách permissions với pagination
	List(ctx context.Context, limit, offset int) ([]*entities.Permission, int64, error)
}
