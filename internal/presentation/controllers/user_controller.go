// Package controllers chứa HTTP request handlers cho user management operations
package controllers

import (
	"net/http"
	"strconv"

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

// UserController - Controller xử lý tất cả operations liên quan đến user management
// Cung cấp endpoints cho CRUD operations, search và admin functions
type UserController struct {
	userUseCase  *usecases.UserUseCase // Use case để xử lý business logic của users
	auditService services.AuditService // Service để ghi log audit trail
	logger       *logger.Logger        // Logger để ghi log ứng dụng
	validator    *validator.Validate   // Validator để validate request data
}

// NewUserController - Constructor để tạo UserController mới
// Khởi tạo tất cả dependencies cần thiết cho user management operations
func NewUserController(
	userUseCase *usecases.UserUseCase,
	auditService services.AuditService,
	logger *logger.Logger,
) *UserController {
	return &UserController{
		userUseCase:  userUseCase,
		auditService: auditService,
		logger:       logger,
		validator:    validator.New(),
	}
}

// @Summary Create a new user
// @Description Create a new user (Admin only)
// @Tags users
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body dto.CreateUserRequest true "User data"
// @Success 201 {object} dto.ApiResponse[dto.UserResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Failure 403 {object} dto.ApiResponse[any]
// @Router /users [post]
// CreateUser - Tạo user mới (chỉ Admin có quyền)
// Luồng xử lý:
// 1. Validate request format và required fields
// 2. Tạo user entity với thông tin từ request
// 3. Call UserUseCase để create user (validation, password hashing)
// 4. Log audit trail cho user creation
// 5. Return user information đã tạo kèm role details
func (uc *UserController) CreateUser(c *gin.Context) {
	var req dto.CreateUserRequest

	// Bind và validate JSON request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request format",
		})
		return
	}

	// Validate các required fields theo struct tags
	if err := uc.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Tạo user entity từ request data
	user := &entities.User{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password, // Sẽ được hash trong UserUseCase
		FullName: req.FullName,
		RoleID:   req.RoleID,
		IsActive: req.IsActive == nil || *req.IsActive, // Mặc định active nếu không specify
	}

	// Create user thông qua UserUseCase (validation, password hashing, etc.)
	if err := uc.userUseCase.CreateUser(c.Request.Context(), user); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Ghi audit log cho user creation với detailed metadata
	currentUserID, _ := middleware.GetCurrentUserID(c)
	uc.auditService.LogAction(
		c.Request.Context(),
		&currentUserID,
		entities.AuditActionCreate,
		entities.AuditResourceTypeUser,
		&user.ID,
		map[string]interface{}{
			"username": user.Username,
			"email":    user.Email,
			"role_id":  user.RoleID.String(),
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Lấy created user với role information để return complete data
	createdUser, err := uc.userUseCase.GetUser(c.Request.Context(), user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve created user",
		})
		return
	}

	// Map user entity sang response DTO
	response := uc.mapUserToResponse(createdUser)

	c.JSON(http.StatusCreated, dto.ApiResponse[dto.UserResponse]{
		Success: true,
		Message: "User created successfully",
		Data:    response,
	})
}

// @Summary Get user by ID
// @Description Get user details by ID
// @Tags users
// @Produce json
// @Security BearerAuth
// @Param id path string true "User ID"
// @Success 200 {object} dto.ApiResponse[dto.UserResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /users/{id} [get]
// GetUser - Lấy thông tin chi tiết của user theo ID
// Luồng xử lý:
// 1. Parse và validate user ID từ URL parameter
// 2. Call UserUseCase để retrieve user với role information
// 3. Map user entity sang response DTO
// 4. Return user details kèm role và permission info
func (uc *UserController) GetUser(c *gin.Context) {
	// Parse user ID từ URL parameter với validation
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid user ID",
		})
		return
	}

	// Lấy user từ database với eager loading role information
	user, err := uc.userUseCase.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Map user entity sang response DTO với role và permission details
	response := uc.mapUserToResponse(user)

	c.JSON(http.StatusOK, dto.ApiResponse[dto.UserResponse]{
		Success: true,
		Data:    response,
	})
}

// @Summary Update user
// @Description Update user information
// @Tags users
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "User ID"
// @Param request body dto.UpdateUserRequest true "Updated user data"
// @Success 200 {object} dto.ApiResponse[dto.UserResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /users/{id} [put]
// UpdateUser - Cập nhật thông tin user existing
// Luồng xử lý:
// 1. Parse và validate user ID từ URL parameter
// 2. Bind và validate request data từ JSON body
// 3. Get existing user để compare changes
// 4. Update user thông qua UserUseCase với validation
// 5. Log audit trail cho user modification
// 6. Return updated user information
func (uc *UserController) UpdateUser(c *gin.Context) {
	// Parse user ID từ URL parameter với validation
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid user ID",
		})
		return
	}

	// Bind request data từ JSON body
	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request data",
		})
		return
	}

	// Lấy existing user để validate và compare changes
	existingUser, err := uc.userUseCase.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Store old values cho audit logging
	oldValues := map[string]interface{}{
		"username":  existingUser.Username,
		"email":     existingUser.Email,
		"full_name": existingUser.FullName,
		"role_id":   existingUser.RoleID.String(),
		"is_active": existingUser.IsActive,
	}

	// Update fields chỉ khi được provide trong request (partial update)
	if req.Username != "" {
		existingUser.Username = req.Username
	}
	if req.Email != "" {
		existingUser.Email = req.Email
	}
	if req.Password != "" {
		existingUser.Password = req.Password // Sẽ được hash trong UseCase
	}
	if req.FullName != "" {
		existingUser.FullName = req.FullName
	}
	if req.RoleID != uuid.Nil {
		existingUser.RoleID = req.RoleID
	}
	if req.IsActive != nil {
		existingUser.IsActive = *req.IsActive
	}

	// Update user thông qua UserUseCase - handles validation, password hashing
	if err := uc.userUseCase.UpdateUser(c.Request.Context(), existingUser); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Ghi audit log cho user update với before/after values
	currentUserID, _ := middleware.GetCurrentUserID(c)
	newValues := map[string]interface{}{
		"username":  existingUser.Username,
		"email":     existingUser.Email,
		"full_name": existingUser.FullName,
		"role_id":   existingUser.RoleID.String(),
		"is_active": existingUser.IsActive,
	}

	uc.auditService.LogAction(
		c.Request.Context(),
		&currentUserID,
		entities.AuditActionUpdate,
		entities.AuditResourceTypeUser,
		&existingUser.ID,
		map[string]interface{}{
			"old_values": oldValues,
			"new_values": newValues,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Lấy updated user với fresh data từ database
	updatedUser, err := uc.userUseCase.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve updated user",
		})
		return
	}

	// Map updated user entity sang response DTO
	response := uc.mapUserToResponse(updatedUser)

	c.JSON(http.StatusOK, dto.ApiResponse[dto.UserResponse]{
		Success: true,
		Message: "User updated successfully",
		Data:    response,
	})
}

// @Summary Delete user
// @Description Delete user (Admin only)
// @Tags users
// @Produce json
// @Security BearerAuth
// @Param id path string true "User ID"
// @Success 200 {object} dto.ApiResponse[any]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /users/{id} [delete]
// DeleteUser - Xóa user khỏi hệ thống (chỉ Admin có quyền)
// Luồng xử lý:
// 1. Parse và validate user ID từ URL parameter
// 2. Get user information trước khi delete để audit logging
// 3. Call UserUseCase để delete user (handles constraint validation)
// 4. Log audit trail cho user deletion
// 5. Return success response
func (uc *UserController) DeleteUser(c *gin.Context) {
	// Parse user ID từ URL parameter với validation
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid user ID",
		})
		return
	}

	// Lấy user information trước khi delete để audit logging
	user, err := uc.userUseCase.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Delete user thông qua UserUseCase - handles constraint validation, cleanup
	if err := uc.userUseCase.DeleteUser(c.Request.Context(), userID); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error()})
		return
	}

	// Ghi audit log cho user deletion với user metadata
	currentUserID, _ := middleware.GetCurrentUserID(c)
	uc.auditService.LogAction(
		c.Request.Context(),
		&currentUserID,
		entities.AuditActionDelete,
		entities.AuditResourceTypeUser,
		&user.ID,
		map[string]interface{}{
			"username": user.Username,
			"email":    user.Email,
			"role_id":  user.RoleID.String(),
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	c.JSON(http.StatusOK, dto.ApiResponse[any]{
		Success: true,
		Message: "User deleted successfully",
	})
}

// @Summary List users
// @Description Get paginated list of users
// @Tags users
// @Produce json
// @Security BearerAuth
// @Param search query string false "Search term"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(10)
// @Success 200 {object} dto.ApiResponse[dto.PaginatedResponse[dto.UserResponse]]
// @Router /users [get]
// ListUsers - Lấy danh sách users với pagination và search
// Luồng xử lý:
// 1. Parse query parameters (search term, pagination)
// 2. Call UserUseCase để retrieve users với filters
// 3. Map user entities sang response DTOs
// 4. Return paginated user list với metadata
func (uc *UserController) ListUsers(c *gin.Context) {
	// Parse search và pagination parameters
	search := c.Query("search")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	// Validate và set default values cho pagination
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 { // Limit để tránh performance issues
		pageSize = 10
	}

	offset := (page - 1) * pageSize

	// Retrieve users từ database với search filtering và pagination
	users, total, err := uc.userUseCase.ListUsers(c.Request.Context(), search, pageSize, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve users",
		})
		return
	}

	// Map user entities sang response DTOs với role information
	userResponses := make([]dto.UserResponse, len(users))
	for i, user := range users {
		userResponses[i] = uc.mapUserToResponse(user)
	}

	// Calculate pagination metadata
	totalPages := (total + int64(pageSize) - 1) / int64(pageSize)

	// Build paginated response với navigation information
	response := dto.PaginatedResponse[dto.UserResponse]{
		Data:        userResponses,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		TotalPages:  int(totalPages),
		HasNext:     page < int(totalPages),
		HasPrevious: page > 1,
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.PaginatedResponse[dto.UserResponse]]{
		Success: true,
		Data:    response,
	})
}

// mapUserToResponse - Helper method để map user entity sang response DTO
// Converts domain entity sang presentation DTO với role và permission information
func (uc *UserController) mapUserToResponse(user *entities.User) dto.UserResponse {
	response := dto.UserResponse{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		FullName:  user.FullName,
		IsActive:  user.IsActive, // Trạng thái active/inactive của user
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}

	// Map role information nếu available (eager loading)
	if user.Role.ID != uuid.Nil {
		response.Role = &dto.RoleResponse{
			ID:          user.Role.ID,
			Name:        user.Role.Name,
			Description: user.Role.Description,
			IsActive:    user.Role.IsActive,
			CreatedAt:   user.Role.CreatedAt,
			UpdatedAt:   user.Role.UpdatedAt,
		}
	}

	return response
}
