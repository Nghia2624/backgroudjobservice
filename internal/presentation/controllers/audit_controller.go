// Package controllers chứa HTTP request handlers cho audit log management
package controllers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"
	"background-job-service/internal/domain/services"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"
	"background-job-service/internal/presentation/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// AuditController - Controller xử lý tất cả operations liên quan đến audit logging
// Cung cấp endpoints để truy vấn audit logs, statistics và compliance reporting
type AuditController struct {
	auditService services.AuditService // Service để xử lý audit operations
	logger       *logger.Logger        // Logger để ghi log ứng dụng
}

// NewAuditController - Constructor để tạo AuditController mới
// Khởi tạo tất cả dependencies cần thiết cho audit management operations
func NewAuditController(auditService services.AuditService, logger *logger.Logger) *AuditController {
	return &AuditController{
		auditService: auditService,
		logger:       logger,
	}
}

// @Summary Get audit logs
// @Description Get audit logs with filtering and pagination
// @Tags audit
// @Produce json
// @Security BearerAuth
// @Param user_id query string false "User ID filter"
// @Param action query string false "Action filter"
// @Param resource_type query string false "Resource type filter"
// @Param resource_id query string false "Resource ID filter"
// @Param start_time query string false "Start time filter (RFC3339)"
// @Param end_time query string false "End time filter (RFC3339)"
// @Param limit query int false "Limit" default(50)
// @Param offset query int false "Offset" default(0)
// @Success 200 {object} dto.ApiResponse[dto.PaginatedResponse[dto.AuditLogResponse]]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Failure 403 {object} dto.ApiResponse[any]
// @Router /audit/logs [get]
// GetAuditLogs - Lấy audit logs với comprehensive filtering và pagination
// Luồng xử lý:
// 1. Parse và validate các query parameters cho filtering
// 2. Build AuditFilters object từ request parameters
// 3. Call AuditService để retrieve logs với filtering criteria
// 4. Map audit logs sang response DTOs với pagination info
// 5. Return paginated audit logs với metadata
func (ac *AuditController) GetAuditLogs(c *gin.Context) {
	// Parse các query parameters cho filtering và pagination
	filters := repositories.AuditFilters{
		Limit:  50, // default
		Offset: 0,  // default
	}

	if userIDStr := c.Query("user_id"); userIDStr != "" {
		if userID, err := uuid.Parse(userIDStr); err == nil {
			filters.UserID = userID
		}
	}

	if action := c.Query("action"); action != "" {
		filters.Action = entities.AuditAction(action)
	}

	if resourceType := c.Query("resource_type"); resourceType != "" {
		filters.ResourceType = entities.AuditResourceType(resourceType)
	}

	if resourceIDStr := c.Query("resource_id"); resourceIDStr != "" {
		if resourceID, err := uuid.Parse(resourceIDStr); err == nil {
			filters.ResourceID = resourceID
		}
	}

	if startTimeStr := c.Query("start_time"); startTimeStr != "" {
		if startTime, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			filters.StartTime = startTime
		}
	}

	if endTimeStr := c.Query("end_time"); endTimeStr != "" {
		if endTime, err := time.Parse(time.RFC3339, endTimeStr); err == nil {
			filters.EndTime = endTime
		}
	}
	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit <= 1000 {
			filters.Limit = limit
		}
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil && offset >= 0 {
			filters.Offset = offset
		}
	}

	// Retrieve audit logs từ database với applied filters
	logs, err := ac.auditService.GetAuditLogs(c.Request.Context(), filters)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve audit logs",
		})
		return
	}

	// Convert audit log entities sang response DTOs với full details
	var logResponses []dto.AuditLogResponse
	for _, log := range logs {
		response := dto.AuditLogResponse{
			ID:           log.ID,
			UserID:       log.UserID,       // User thực hiện action
			Username:     log.Username,     // Username cho display
			Action:       log.Action,       // CREATE, UPDATE, DELETE, etc.
			ResourceType: log.ResourceType, // JOB, USER, ROLE, etc.
			ResourceID:   log.ResourceID,   // ID của resource được affected
			OldValues:    log.OldValues,    // Values trước khi change (JSON)
			NewValues:    log.NewValues,    // Values sau khi change (JSON)
			IPAddress:    log.IPAddress,    // Client IP address
			UserAgent:    log.UserAgent,    // Browser/client user agent
			Success:      log.Success,      // Action success/failure
			ErrorMessage: log.ErrorMsg,     // Error details nếu failed
			Metadata:     log.Metadata,     // Additional context data
			CreatedAt:    log.CreatedAt,    // Timestamp của action
		}
		logResponses = append(logResponses, response)
	}

	// Build paginated response với navigation metadata
	// Note: Tính pagination đơn giản, có thể cải thiện với total count từ database
	paginatedResponse := dto.PaginatedResponse[dto.AuditLogResponse]{
		Data:        logResponses,
		Total:       int64(len(logResponses)), // Should be actual total from DB
		Page:        (filters.Offset / filters.Limit) + 1,
		PageSize:    filters.Limit,
		TotalPages:  1,                                  // Should calculate based on actual total
		HasNext:     len(logResponses) == filters.Limit, // Estimate
		HasPrevious: filters.Offset > 0,
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.PaginatedResponse[dto.AuditLogResponse]]{
		Success: true,
		Data:    paginatedResponse,
	})
}

// @Summary Get audit statistics
// @Description Get audit statistics for a time period
// @Tags audit
// @Produce json
// @Security BearerAuth
// @Param start_time query string true "Start time (RFC3339)"
// @Param end_time query string true "End time (RFC3339)"
// @Success 200 {object} dto.ApiResponse[dto.AuditStatisticsResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Failure 403 {object} dto.ApiResponse[any]
// @Router /audit/statistics [get]
// GetAuditStatistics - Lấy thống kê audit logs cho compliance reporting
// Luồng xử lý:
// 1. Parse và validate time range parameters
// 2. Call AuditService để calculate statistics cho time period
// 3. Return comprehensive audit statistics
func (ac *AuditController) GetAuditStatistics(c *gin.Context) {
	// Parse required time range parameters
	startTimeStr := c.Query("start_time")
	endTimeStr := c.Query("end_time")

	// Validate required time parameters
	if startTimeStr == "" || endTimeStr == "" {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "start_time and end_time are required",
		})
		return
	}

	// Parse start_time với RFC3339 format
	startTime, err := time.Parse(time.RFC3339, startTimeStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid start_time format, use RFC3339",
		})
		return
	}

	// Parse end_time với RFC3339 format
	endTime, err := time.Parse(time.RFC3339, endTimeStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid end_time format, use RFC3339",
		})
		return
	}
	// Calculate audit statistics từ database cho time range
	stats, err := ac.auditService.GetStatistics(c.Request.Context(), startTime, endTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve audit statistics",
		})
		return
	}

	// Build statistics response với comprehensive metrics
	response := dto.AuditStatisticsResponse{
		TotalRecords:       stats.TotalRecords,       // Tổng số audit records
		ActionCounts:       stats.ActionCounts,       // Count theo action type (CREATE, UPDATE, etc.)
		ResourceTypeCounts: stats.ResourceTypeCounts, // Count theo resource type (JOB, USER, etc.)
		TopUsers:           stats.TopUsers,           // Users có nhiều actions nhất
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.AuditStatisticsResponse]{
		Success: true,
		Data:    response,
	})
}

// @Summary Cleanup old audit logs
// @Description Cleanup audit logs older than specified retention period
// @Tags audit
// @Produce json
// @Security BearerAuth
// @Param retention_days query int false "Retention days" default(90)
// @Success 200 {object} dto.ApiResponse[dto.CleanupResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Failure 403 {object} dto.ApiResponse[any]
// @Router /audit/cleanup [post]
// CleanupAuditLogs - Cleanup audit logs cũ để manage storage và performance
// Luồng xử lý:
// 1. Parse retention period từ query parameter
// 2. Call AuditService để delete logs older than retention period
// 3. Log cleanup action cho audit trail
// 4. Return cleanup statistics
func (ac *AuditController) CleanupAuditLogs(c *gin.Context) {
	// Parse retention period với default value
	retentionDays := 90 // default retention period
	if retentionStr := c.Query("retention_days"); retentionStr != "" {
		if days, err := strconv.Atoi(retentionStr); err == nil && days > 0 {
			retentionDays = days
		}
	}

	// Thực hiện cleanup old audit logs từ database
	deletedCount, err := ac.auditService.CleanupOldLogs(c.Request.Context(), retentionDays)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to cleanup audit logs",
		})
		return
	}

	// Ghi log cleanup action để audit trail (meta-audit)
	userID, _ := middleware.GetCurrentUserID(c)
	ac.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionDelete,
		entities.AuditResourceTypeAuth, // hoặc AuditResourceTypeAudit nếu có
		nil,
		map[string]interface{}{
			"operation":      "cleanup",
			"retention_days": retentionDays,
			"deleted_count":  deletedCount,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)
	// Build cleanup response với statistics
	response := dto.CleanupResponse{
		DeletedCount: deletedCount,
		CutoffTime:   time.Now().AddDate(0, 0, -retentionDays), // Cutoff date
		Message:      fmt.Sprintf("Deleted %d audit log entries older than %d days", deletedCount, retentionDays),
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.CleanupResponse]{
		Success: true,
		Message: "Audit logs cleaned up successfully",
		Data:    response,
	})
}
