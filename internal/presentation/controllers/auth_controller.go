package controllers

import (
	"net/http"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/services"
	"background-job-service/internal/domain/usecases"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"
	"background-job-service/internal/presentation/middleware"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/zap"
)

// AuthController - Controller xử lý tất cả các hoạt động liên quan đến authentication
// Bao gồm: đăng nhập, đăng ký, lấy thông tin profile user
// Tích hợp với audit logging để track tất cả auth activities
type AuthController struct {
	userUseCase    *usecases.UserUseCase      // Use case để xử lý business logic của user
	authMiddleware *middleware.AuthMiddleware // Middleware xử lý JWT và authentication
	auditService   services.AuditService      // Service để ghi log audit trail
	logger         *logger.Logger             // Logger để ghi log ứng dụng
	validator      *validator.Validate        // Validator để validate request data
}

// NewAuthController - Constructor để tạo AuthController mới
// Khởi tạo tất cả dependencies cần thiết cho authentication operations
func NewAuthController(
	userUseCase *usecases.UserUseCase,
	authMiddleware *middleware.AuthMiddleware,
	auditService services.AuditService,
	logger *logger.Logger,
) *AuthController {
	return &AuthController{
		userUseCase:    userUseCase,
		authMiddleware: authMiddleware,
		auditService:   auditService,
		logger:         logger,
		validator:      validator.New(),
	}
}

// @Summary User login
// @Description Authenticate user and return JWT token
// @Tags auth
// @Accept json
// @Produce json
// @Param request body dto.LoginRequest true "Login credentials"
// @Success 200 {object} dto.ApiResponse[dto.LoginResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Router /auth/login [post]
// Login - Xử lý đăng nhập user
// Luồng xử lý:
// 1. Validate request format và required fields
// 2. Authenticate user credentials qua UserUseCase
// 3. Generate JWT token với expiry 24h
// 4. Log audit trail cho login attempt (success/failed)
// 5. Return token và user information
func (ac *AuthController) Login(c *gin.Context) {
	var req dto.LoginRequest
	// Bind và validate JSON request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request format",
		})
		return
	}

	// Validate các required fields theo struct tags
	if err := ac.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Authenticate user với username/password
	user, err := ac.userUseCase.AuthenticateUser(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		// Log failed login attempt cho security monitoring
		ac.logger.LogAuthAttempt(req.Username, false, c.ClientIP())
		// Ghi audit log cho failed login
		ac.auditService.LogAction(
			c.Request.Context(),
			nil, // Không có authenticated user vì login failed
			entities.AuditActionLogin,
			entities.AuditResourceTypeAuth,
			nil,
			map[string]interface{}{
				"username": req.Username,
				"success":  false,
				"reason":   "invalid_credentials",
			},
			c.ClientIP(),
			c.GetHeader("User-Agent"),
		)
		c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid credentials",
		})
		return
	}
	// Generate JWT token với thời gian sống 24 giờ
	expiry := 24 * time.Hour
	token, err := ac.authMiddleware.GenerateToken(user.ID, user.Username, user.RoleID, expiry)
	if err != nil {
		ac.logger.Error("Failed to generate token", zap.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to generate token",
		})
		return
	}

	// Log successful login attempt
	ac.logger.LogAuthAttempt(req.Username, true, c.ClientIP())

	// Ghi audit log cho successful login
	ac.auditService.LogAction(
		c.Request.Context(),
		&user.ID, // User đã authenticate thành công
		entities.AuditActionLogin,
		entities.AuditResourceTypeAuth,
		&user.ID,
		map[string]interface{}{
			"username": req.Username,
			"success":  true,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Tạo response với token và user information
	response := dto.LoginResponse{
		Token:     token,
		ExpiresAt: time.Now().Add(expiry),
		User: dto.UserResponse{
			ID:        user.ID,
			Username:  user.Username,
			Email:     user.Email,
			FullName:  user.FullName,
			IsActive:  user.IsActive,
			CreatedAt: user.CreatedAt,
			UpdatedAt: user.UpdatedAt,
		},
	}

	// Include role information nếu user có role
	if user.Role.ID != (entities.Role{}.ID) {
		response.User.Role = &dto.RoleResponse{
			ID:          user.Role.ID,
			Name:        user.Role.Name,
			Description: user.Role.Description,
			IsActive:    user.Role.IsActive,
			CreatedAt:   user.Role.CreatedAt,
			UpdatedAt:   user.Role.UpdatedAt,
		}
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.LoginResponse]{
		Success: true,
		Data:    response,
	})
}

// @Summary User registration
// @Description Register a new user
// @Tags auth
// @Accept json
// @Produce json
// @Param request body dto.RegisterRequest true "Registration data"
// @Success 201 {object} dto.ApiResponse[dto.UserResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Router /auth/register [post]
// Register - Xử lý đăng ký user mới
// Luồng xử lý:
// 1. Validate request format và required fields
// 2. Tạo user entity với thông tin từ request
// 3. Call UserUseCase để create user (hash password, validate unique constraints)
// 4. Log audit trail cho user creation
// 5. Return thông tin user đã tạo kèm role
func (ac *AuthController) Register(c *gin.Context) {
	var req dto.RegisterRequest
	// Bind và validate JSON request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request format",
		})
		return
	}
	// Validate các required fields theo struct tags
	if err := ac.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Tạo user entity từ registration request
	user := &entities.User{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password, // Sẽ được hash trong UserUseCase
		FullName: req.FullName,
		RoleID:   req.RoleID,
		IsActive: true, // User mới mặc định active
	}
	// Create user thông qua UserUseCase (validation, password hashing, etc.)
	if err := ac.userUseCase.CreateUser(c.Request.Context(), user); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Ghi audit log cho user creation
	ac.auditService.LogAction(
		c.Request.Context(),
		nil, // Không có authenticated user cho registration
		entities.AuditActionCreate,
		entities.AuditResourceTypeUser,
		&user.ID,
		map[string]interface{}{
			"username": user.Username,
			"email":    user.Email,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Get created user with role
	createdUser, err := ac.userUseCase.GetUser(c.Request.Context(), user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve created user",
		})
		return
	}

	response := dto.UserResponse{
		ID:        createdUser.ID,
		Username:  createdUser.Username,
		Email:     createdUser.Email,
		FullName:  createdUser.FullName,
		IsActive:  createdUser.IsActive,
		CreatedAt: createdUser.CreatedAt,
		UpdatedAt: createdUser.UpdatedAt,
	}

	if createdUser.Role.ID != (entities.Role{}.ID) {
		response.Role = &dto.RoleResponse{
			ID:          createdUser.Role.ID,
			Name:        createdUser.Role.Name,
			Description: createdUser.Role.Description,
			IsActive:    createdUser.Role.IsActive,
			CreatedAt:   createdUser.Role.CreatedAt,
			UpdatedAt:   createdUser.Role.UpdatedAt,
		}
	}

	c.JSON(http.StatusCreated, dto.ApiResponse[dto.UserResponse]{
		Success: true,
		Message: "User created successfully",
		Data:    response,
	})
}

// @Summary Get current user profile
// @Description Get the profile of the currently authenticated user
// @Tags auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} dto.ApiResponse[dto.UserResponse]
// @Failure 401 {object} dto.ApiResponse[any]
// @Router /auth/profile [get]
// GetProfile - Lấy thông tin profile của user hiện tại
// Luồng xử lý:
// 1. Extract user ID từ JWT middleware context
// 2. Retrieve user information từ database
// 3. Return user data kèm role information
func (ac *AuthController) GetProfile(c *gin.Context) { // Lấy user ID từ context đã được set bởi auth middleware
	userID, exists := middleware.GetCurrentUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	// Lấy thông tin user từ database bao gồm role
	user, err := ac.userUseCase.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Tạo response với user information
	response := dto.UserResponse{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		FullName:  user.FullName,
		IsActive:  user.IsActive,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt}

	// Include role information nếu user có role
	if user.Role.ID != (entities.Role{}.ID) {
		response.Role = &dto.RoleResponse{
			ID:          user.Role.ID,
			Name:        user.Role.Name,
			Description: user.Role.Description,
			IsActive:    user.Role.IsActive,
			CreatedAt:   user.Role.CreatedAt,
			UpdatedAt:   user.Role.UpdatedAt,
		}
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.UserResponse]{
		Success: true,
		Data:    response,
	})
}
