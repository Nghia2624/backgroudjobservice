// Package database chứa implementations của database repositories
// File này implement Role và Permission repositories cho RBAC system trong PostgreSQL
package database

import (
	"context"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// roleRepository - Implementation của RoleRepository interface
// Quản lý roles trong RBAC system với permission assignments
type roleRepository struct {
	db *gorm.DB // GORM database connection
}

// NewRoleRepository - Constructor tạo role repository implementation
// Khởi tạo repository với GORM connection để quản lý roles và permissions
func NewRoleRepository(db *gorm.DB) repositories.RoleRepository {
	return &roleRepository{db: db}
}

// Create - Tạo role mới trong RBAC system
// Lưu trữ role information bao gồm name, description, active status
func (r *roleRepository) Create(ctx context.Context, role *entities.Role) error {
	return r.db.WithContext(ctx).Create(role).Error
}

// GetByID - Lấy role theo ID với eager loading permissions
// Sử dụng Preload để load related permissions cho complete role information
func (r *roleRepository) GetByID(ctx context.Context, id uuid.UUID) (*entities.Role, error) {
	var role entities.Role
	err := r.db.WithContext(ctx).Preload("Permissions").First(&role, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &role, nil
}

// GetByName - Tìm role theo name với permission details
// Sử dụng cho role lookup và permission checking trong authentication
func (r *roleRepository) GetByName(ctx context.Context, name string) (*entities.Role, error) {
	var role entities.Role
	err := r.db.WithContext(ctx).Preload("Permissions").First(&role, "name = ?", name).Error
	if err != nil {
		return nil, err
	}
	return &role, nil
}

// Update - Cập nhật role information trong database
// Sử dụng để modify role details như name, description, active status
func (r *roleRepository) Update(ctx context.Context, role *entities.Role) error {
	return r.db.WithContext(ctx).Save(role).Error
}

// Delete - Xóa role khỏi RBAC system
// Handles cascade deletion của role permissions và user role assignments
func (r *roleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&entities.Role{}, "id = ?", id).Error
}

// List - Lấy tất cả roles trong system với permissions
// Return roles sorted by creation date với eager loaded permissions
func (r *roleRepository) List(ctx context.Context) ([]*entities.Role, error) {
	var roles []*entities.Role

	// Retrieve all roles với eager loading permissions, sorted by newest first
	err := r.db.WithContext(ctx).
		Preload("Permissions").
		Order("created_at DESC").
		Find(&roles).Error

	return roles, err
}

// GetRolePermissions - Lấy tất cả permissions của role cụ thể
// Sử dụng JOIN query để efficient retrieval từ many-to-many relationship
func (r *roleRepository) GetRolePermissions(ctx context.Context, roleID uuid.UUID) ([]*entities.Permission, error) {
	var permissions []*entities.Permission
	err := r.db.WithContext(ctx).
		Table("permissions").
		Joins("JOIN role_permissions ON permissions.id = role_permissions.permission_id").
		Where("role_permissions.role_id = ?", roleID).
		Find(&permissions).Error

	return permissions, err
}

// AssignPermission - Assign permission mới cho role
// Sử dụng ON CONFLICT DO NOTHING để tránh duplicate assignments
func (r *roleRepository) AssignPermission(ctx context.Context, roleID, permissionID uuid.UUID) error {
	return r.db.WithContext(ctx).Exec(
		"INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?) ON CONFLICT DO NOTHING",
		roleID, permissionID,
	).Error
}

// RemovePermission - Remove permission assignment từ role
// Clean up many-to-many relationship trong role_permissions table
func (r *roleRepository) RemovePermission(ctx context.Context, roleID, permissionID uuid.UUID) error {
	return r.db.WithContext(ctx).Exec(
		"DELETE FROM role_permissions WHERE role_id = ? AND permission_id = ?",
		roleID, permissionID,
	).Error
}

// permissionRepository - Implementation của PermissionRepository interface
// Quản lý system permissions cho RBAC authorization
type permissionRepository struct {
	db *gorm.DB // GORM database connection
}

// NewPermissionRepository - Constructor tạo permission repository implementation
// Khởi tạo repository để quản lý system permissions và resource access controls
func NewPermissionRepository(db *gorm.DB) repositories.PermissionRepository {
	return &permissionRepository{db: db}
}

// Create - Tạo permission mới trong system
// Define new permission với name, description, resource, action details
func (r *permissionRepository) Create(ctx context.Context, permission *entities.Permission) error {
	return r.db.WithContext(ctx).Create(permission).Error
}

// GetByID - Lấy permission theo ID cụ thể
// Retrieve detailed permission information cho authorization checks
func (r *permissionRepository) GetByID(ctx context.Context, id uuid.UUID) (*entities.Permission, error) {
	var permission entities.Permission
	err := r.db.WithContext(ctx).First(&permission, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &permission, nil
}

// GetByName - Tìm permission theo name trong system
// Sử dụng cho việc lookup và kiểm tra quyền truy cập tài nguyên
func (r *permissionRepository) GetByName(ctx context.Context, name string) (*entities.Permission, error) {
	var permission entities.Permission
	err := r.db.WithContext(ctx).First(&permission, "name = ?", name).Error
	if err != nil {
		return nil, err
	}
	return &permission, nil
}

// Update - Cập nhật permission information trong database
// Sử dụng để modify permission details như name, description, resource, action
func (r *permissionRepository) Update(ctx context.Context, permission *entities.Permission) error {
	return r.db.WithContext(ctx).Save(permission).Error
}

// Delete - Xóa permission khỏi system
// Handles việc gỡ bỏ quyền truy cập tài nguyên khỏi roles và users
func (r *permissionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&entities.Permission{}, "id = ?", id).Error
}

// List - Lấy danh sách permissions với phân trang
// Trả về permissions cùng với tổng số lượng cho việc phân trang
func (r *permissionRepository) List(ctx context.Context, limit, offset int) ([]*entities.Permission, int64, error) {
	var permissions []*entities.Permission
	var total int64

	// Get total count
	if err := r.db.WithContext(ctx).Model(&entities.Permission{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Get permissions with pagination
	err := r.db.WithContext(ctx).
		Limit(limit).
		Offset(offset).
		Find(&permissions).Error

	return permissions, total, err
}
