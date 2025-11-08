// Package repositories chứa interface definitions cho audit logging và compliance
package repositories

import (
	"context"
	"time"

	"background-job-service/internal/domain/entities"

	"github.com/google/uuid"
)

// AuditRepository - Interface định nghĩa các operations cho audit log management
// Cung cấp comprehensive audit trail cho tất cả system activities
type AuditRepository interface {
	// Create - Tạo audit log entry mới cho system events
	Create(ctx context.Context, audit *entities.AuditLog) error

	// FindByID - Tìm audit log theo ID
	FindByID(ctx context.Context, id uuid.UUID) (*entities.AuditLog, error)

	// FindByFilters - Tìm audit logs với various filtering criteria
	FindByFilters(ctx context.Context, filters AuditFilters) ([]*entities.AuditLog, error)

	// GetStatistics - Lấy thống kê audit logs trong khoảng thời gian
	GetStatistics(ctx context.Context, startTime, endTime time.Time) (*AuditStatistics, error)

	// CleanupOldRecords - Dọn dẹp audit records cũ để tiết kiệm storage
	CleanupOldRecords(ctx context.Context, olderThan time.Time) (int64, error)

	// GetLastActivityByUser - Lấy hoạt động cuối cùng của user để security monitoring
	GetLastActivityByUser(ctx context.Context, userID uuid.UUID) (*entities.AuditLog, error)
}

// AuditFilters - Struct chứa các tiêu chí filtering cho audit log queries
// Hỗ trợ multi-dimensional filtering để tìm kiếm audit records cụ thể
type AuditFilters struct {
	UserID       uuid.UUID                  `json:"user_id"`       // Filter theo user thực hiện action
	Action       entities.AuditAction       `json:"action"`        // Filter theo loại action (CREATE, UPDATE, DELETE, etc.)
	ResourceType entities.AuditResourceType `json:"resource_type"` // Filter theo loại resource (JOB, USER, ROLE, etc.)
	ResourceID   uuid.UUID                  `json:"resource_id"`   // Filter theo resource cụ thể
	StartTime    time.Time                  `json:"start_time"`    // Thời gian bắt đầu cho time range filter
	EndTime      time.Time                  `json:"end_time"`      // Thời gian kết thúc cho time range filter
	Limit        int                        `json:"limit"`         // Số lượng records tối đa trả về
	Offset       int                        `json:"offset"`        // Offset cho pagination
}

// AuditStatistics - Struct chứa thống kê tổng hợp về audit logs
// Cung cấp insights về user activities và system usage patterns
type AuditStatistics struct {
	TotalRecords       int64            `json:"total_records"`        // Tổng số audit records
	ActionCounts       map[string]int64 `json:"action_counts"`        // Số lượng theo từng loại action
	ResourceTypeCounts map[string]int64 `json:"resource_type_counts"` // Số lượng theo từng loại resource
	TopUsers           map[string]int64 `json:"top_users"`            // Top users theo số lượng activities
}
