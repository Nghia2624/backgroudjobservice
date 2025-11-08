// Package controllers chứa HTTP request handlers cho role management operations
package controllers

import (
	"net/http"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/services"
	"background-job-service/internal/domain/usecases"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"
	"background-job-service/internal/presentation/middleware"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// RoleController - Controller xử lý tất cả operations liên quan đến role management
// Cung cấp endpoints cho CRUD operations và permission assignment trong RBAC system
type RoleController struct {
	userUseCase  *usecases.UserUseCase // Use case để xử lý business logic của users và roles
	auditService services.AuditService // Service để ghi log audit trail
	logger       *logger.Logger        // Logger để ghi log ứng dụng
	validator    *validator.Validate   // Validator để validate request data
}

// NewRoleController - Constructor để tạo RoleController mới
// Khởi tạo tất cả dependencies cần thiết cho role management operations
func NewRoleController(
	userUseCase *usecases.UserUseCase,
	auditService services.AuditService,
	logger *logger.Logger,
) *RoleController {
	return &RoleController{
		userUseCase:  userUseCase,
		auditService: auditService,
		logger:       logger,
		validator:    validator.New(),
	}
}

// @Summary Create a new role
// @Description Create a new role (Admin only)
// @Tags roles
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body dto.CreateRoleRequest true "Role data"
// @Success 201 {object} dto.ApiResponse[dto.RoleResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Failure 403 {object} dto.ApiResponse[any]
// @Router /roles [post]
// CreateRole - Tạo role mới trong RBAC system (chỉ Admin có quyền)
// Luồng xử lý:
// 1. Validate request format và required fields
// 2. Tạo role entity với thông tin từ request
// 3. Call UserUseCase để create role với validation
// 4. Log audit trail cho role creation
// 5. Return role information đã tạo
func (rc *RoleController) CreateRole(c *gin.Context) {
	var req dto.CreateRoleRequest

	// Bind và validate JSON request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request format",
		})
		return
	}

	// Validate các required fields theo struct tags
	if err := rc.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Tạo role entity từ request data
	role := &entities.Role{
		Name:        req.Name,
		Description: req.Description,
		IsActive:    req.IsActive == nil || *req.IsActive, // Mặc định active nếu không specify
	}

	// Create role thông qua UserUseCase (validation, uniqueness checks)
	if err := rc.userUseCase.CreateRole(c.Request.Context(), role); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Ghi audit log cho role creation
	userID, _ := middleware.GetCurrentUserID(c)
	rc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionCreate,
		entities.AuditResourceTypeRole,
		&role.ID,
		map[string]interface{}{
			"role_name":   role.Name,
			"description": role.Description,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Get created role
	createdRole, err := rc.userUseCase.GetRole(c.Request.Context(), role.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve created role",
		})
		return
	}

	response := rc.mapRoleToResponse(createdRole)

	c.JSON(http.StatusCreated, dto.ApiResponse[dto.RoleResponse]{
		Success: true,
		Message: "Role created successfully",
		Data:    response,
	})
}

// @Summary Get role by ID
// @Description Get role details by ID
// @Tags roles
// @Produce json
// @Security BearerAuth
// @Param id path string true "Role ID"
// @Success 200 {object} dto.ApiResponse[dto.RoleResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /roles/{id} [get]
// GetRole - Lấy thông tin chi tiết role theo ID
// Luồng xử lý:
// 1. Parse và validate UUID format của role ID
// 2. Gọi UserUseCase để lấy role với permissions
// 3. Map entity sang response DTO
// 4. Return role information bao gồm permissions list
func (rc *RoleController) GetRole(c *gin.Context) {
	roleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid role ID format",
		})
		return
	}

	role, err := rc.userUseCase.GetRole(c.Request.Context(), roleID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Role not found",
		})
		return
	}

	response := rc.mapRoleToResponse(role)

	c.JSON(http.StatusOK, dto.ApiResponse[dto.RoleResponse]{
		Success: true,
		Data:    response,
	})
}

// @Summary Update role
// @Description Update role information
// @Tags roles
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Role ID"
// @Param request body dto.UpdateRoleRequest true "Updated role data"
// @Success 200 {object} dto.ApiResponse[dto.RoleResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /roles/{id} [put]
// UpdateRole - Cập nhật thông tin role (Admin only)
// Luồng xử lý:
// 1. Parse và validate role ID từ URL parameter
// 2. Bind và validate request body với UpdateRoleRequest
// 3. Lấy existing role để kiểm tra tồn tại
// 4. Update chỉ các fields được provide trong request (partial update)
// 5. Call UserUseCase để update role với validation
// 6. Log audit trail cho role modification
// 7. Return updated role information
func (rc *RoleController) UpdateRole(c *gin.Context) {
	roleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid role ID format",
		})
		return
	}

	var req dto.UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request format",
		})
		return
	}
	if err := rc.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Lấy existing role để kiểm tra tồn tại và prepare for update
	existingRole, err := rc.userUseCase.GetRole(c.Request.Context(), roleID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Role not found",
		})
		return
	}

	// Update fields chỉ khi được provide trong request (partial update pattern)
	if req.Name != "" {
		existingRole.Name = req.Name
	}
	if req.Description != "" {
		existingRole.Description = req.Description
	}
	if req.IsActive != nil {
		existingRole.IsActive = *req.IsActive
	}

	// Update role thông qua UserUseCase với business validation
	if err := rc.userUseCase.UpdateRole(c.Request.Context(), existingRole); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Log role update
	userID, _ := middleware.GetCurrentUserID(c)
	rc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionUpdate,
		entities.AuditResourceTypeRole,
		&roleID,
		map[string]interface{}{
			"role_name":   existingRole.Name,
			"description": existingRole.Description,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Get updated role
	updatedRole, err := rc.userUseCase.GetRole(c.Request.Context(), roleID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve updated role",
		})
		return
	}

	response := rc.mapRoleToResponse(updatedRole)

	c.JSON(http.StatusOK, dto.ApiResponse[dto.RoleResponse]{
		Success: true,
		Message: "Role updated successfully",
		Data:    response,
	})
}

// @Summary Delete role
// @Description Delete role (Admin only)
// @Tags roles
// @Produce json
// @Security BearerAuth
// @Param id path string true "Role ID"
// @Success 200 {object} dto.ApiResponse[any]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /roles/{id} [delete]
// DeleteRole - Xóa role khỏi RBAC system (chỉ Admin có quyền)
// Luồng xử lý:
// 1. Parse và validate role ID từ URL parameter
// 2. Lấy role information trước khi xóa để audit logging
// 3. Call UserUseCase để delete role với business validation
// 4. Log audit trail cho role deletion với context
// 5. Return success confirmation
func (rc *RoleController) DeleteRole(c *gin.Context) {
	roleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid role ID format",
		})
		return
	}
	// Lấy role information trước khi xóa để ghi audit log
	role, err := rc.userUseCase.GetRole(c.Request.Context(), roleID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Role not found",
		})
		return
	}

	// Delete role thông qua UserUseCase với business validation và cascade cleanup
	if err := rc.userUseCase.DeleteRole(c.Request.Context(), roleID); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}
	// Ghi audit log cho role deletion với context information
	userID, _ := middleware.GetCurrentUserID(c)
	rc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionDelete,
		entities.AuditResourceTypeRole,
		&roleID,
		map[string]interface{}{
			"deleted_role": role.Name,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	c.JSON(http.StatusOK, dto.ApiResponse[any]{
		Success: true,
		Message: "Role deleted successfully",
	})
}

// @Summary List roles
// @Description Get all roles
// @Tags roles
// @Produce json
// @Security BearerAuth
// @Success 200 {object} dto.ApiResponse[[]dto.RoleResponse]
// @Router /roles [get]
// ListRoles - Lấy danh sách tất cả roles trong RBAC system
// Luồng xử lý:
// 1. Call UserUseCase để lấy tất cả roles với permissions
// 2. Map từng role entity sang response DTO với permission details
// 3. Return danh sách roles kèm permission information
func (rc *RoleController) ListRoles(c *gin.Context) {
	roles, err := rc.userUseCase.ListRoles(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve roles",
		})
		return
	}
	// Map roles entities sang response DTOs với permission details
	roleResponses := make([]dto.RoleResponse, len(roles))
	for i, role := range roles {
		roleResponses[i] = rc.mapRoleToResponse(role)
	}

	c.JSON(http.StatusOK, dto.ApiResponse[[]dto.RoleResponse]{
		Success: true,
		Data:    roleResponses,
	})
}

// mapRoleToResponse - Helper method để map role entity sang response DTO
// Transform role entity thành RoleResponse với complete permission information
// Bao gồm eager loading permissions và mapping sang PermissionResponse DTOs
func (rc *RoleController) mapRoleToResponse(role *entities.Role) dto.RoleResponse {
	response := dto.RoleResponse{
		ID:          role.ID,
		Name:        role.Name,
		Description: role.Description,
		IsActive:    role.IsActive,
		CreatedAt:   role.CreatedAt,
		UpdatedAt:   role.UpdatedAt,
	}
	// Map permissions nếu có được eager loaded từ database
	if len(role.Permissions) > 0 {
		permissions := make([]dto.PermissionResponse, len(role.Permissions))
		for i, permission := range role.Permissions {
			permissions[i] = dto.PermissionResponse{
				ID:          permission.ID,
				Name:        permission.Name,
				Resource:    permission.Resource,
				Action:      permission.Action,
				Description: permission.Description,
				CreatedAt:   permission.CreatedAt,
				UpdatedAt:   permission.UpdatedAt,
			}
		}
		response.Permissions = permissions
	}

	return response
}
