// Package services chứa permission service cho RBAC (Role-Based Access Control)
package services

import (
	"context"
	"fmt"

	"background-job-service/internal/domain/repositories"

	"github.com/google/uuid"
)

// PermissionService - Interface định nghĩa các operations cho permission checking
// Cung cấp methods để kiểm tra quyền hạn của user trong RBAC system
type PermissionService interface {
	// HasPermission - Kiểm tra xem user có permission cụ thể hay không
	// Dựa trên role của user và resource/action được yêu cầu
	HasPermission(ctx context.Context, userID, roleID uuid.UUID, resource, action string) (bool, error)

	// ListUserPermissions - Lấy danh sách tất cả permissions của user
	// Return list of permission strings in format "resource.action"
	ListUserPermissions(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// permissionServiceImpl - Concrete implementation của PermissionService
type permissionServiceImpl struct {
	roleRepository repositories.RoleRepository // Repository để access role và permission data
}

// NewPermissionService - Constructor tạo PermissionService mới
// Khởi tạo service với role repository dependency
func NewPermissionService(roleRepo repositories.RoleRepository) PermissionService {
	return &permissionServiceImpl{
		roleRepository: roleRepo,
	}
}

// HasPermission - Implementation kiểm tra permission của user
// Logic: Lấy permissions của role → So sánh với required resource.action
func (s *permissionServiceImpl) HasPermission(ctx context.Context, userID, roleID uuid.UUID, resource, action string) (bool, error) {
	// Lấy danh sách permissions của role
	permissions, err := s.roleRepository.GetRolePermissions(ctx, roleID)
	if err != nil {
		return false, fmt.Errorf("failed to get role permissions: %w", err)
	}

	// Tạo permission key cần kiểm tra (format: "resource.action")
	permKey := fmt.Sprintf("%s.%s", resource, action)

	// Kiểm tra xem role có permission này không
	for _, perm := range permissions {
		if fmt.Sprintf("%s.%s", perm.Resource, perm.Action) == permKey {
			return true, nil
		}
	}

	// Không tìm thấy permission → deny access
	return false, nil
}

// ListUserPermissions - Implementation lấy tất cả permissions của user
// TODO: Cần implement logic để lấy user role và permissions từ database
func (s *permissionServiceImpl) ListUserPermissions(ctx context.Context, userID uuid.UUID) ([]string, error) {
	// TODO: Get user's role and permissions from database
	// Logic sẽ bao gồm:
	// 1. Lấy user từ database để get roleID
	// 2. Lấy permissions của role đó
	// 3. Convert thành list of permission strings
	return nil, nil
}
