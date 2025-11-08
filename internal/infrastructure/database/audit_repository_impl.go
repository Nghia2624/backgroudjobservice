// Package database chứa implementations của database repositories
// File này implement AuditRepository interface để quản lý audit logs trong PostgreSQL
package database

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"
)

// auditRepositoryImpl - Implementation của AuditRepository interface
// Sử dụng GORM để tương tác với PostgreSQL database cho audit logging
type auditRepositoryImpl struct {
	db *gorm.DB // GORM database connection
}

// NewAuditRepository - Constructor tạo audit repository implementation mới
// Khởi tạo repository với GORM database connection để quản lý audit logs
func NewAuditRepository(db *gorm.DB) repositories.AuditRepository {
	return &auditRepositoryImpl{
		db: db,
	}
}

// Create - Tạo audit log record mới trong database
// Lưu trữ toàn bộ thông tin audit trail cho compliance và security monitoring
func (r *auditRepositoryImpl) Create(ctx context.Context, audit *entities.AuditLog) error {
	return r.db.WithContext(ctx).Create(audit).Error
}

// FindByID - Tìm audit log theo ID cụ thể
// Sử dụng cho việc retrieve detailed audit information
func (r *auditRepositoryImpl) FindByID(ctx context.Context, id uuid.UUID) (*entities.AuditLog, error) {
	var audit entities.AuditLog
	err := r.db.WithContext(ctx).First(&audit, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &audit, nil
}

// FindByFilters - Tìm audit logs với comprehensive filtering và pagination
// Hỗ trợ filtering theo: user, action, resource type, resource ID, time range
// Sử dụng cho audit reports, compliance checking, security analysis
func (r *auditRepositoryImpl) FindByFilters(ctx context.Context, filters repositories.AuditFilters) ([]*entities.AuditLog, error) {
	query := r.db.WithContext(ctx).Model(&entities.AuditLog{})

	// Filter theo user ID để track actions của specific user
	if filters.UserID != uuid.Nil {
		query = query.Where("user_id = ?", filters.UserID)
	}

	// Filter theo action type (CREATE, UPDATE, DELETE, EXECUTE, etc.)
	if filters.Action != "" {
		query = query.Where("action = ?", filters.Action)
	}

	// Filter theo resource type (JOB, USER, ROLE, etc.)
	if filters.ResourceType != "" {
		query = query.Where("resource_type = ?", filters.ResourceType)
	}

	// Filter theo specific resource ID
	if filters.ResourceID != uuid.Nil {
		query = query.Where("resource_id = ?", filters.ResourceID)
	}

	// Filter theo time range để compliance reporting
	if !filters.StartTime.IsZero() {
		query = query.Where("created_at >= ?", filters.StartTime)
	}

	if !filters.EndTime.IsZero() {
		query = query.Where("created_at <= ?", filters.EndTime)
	}

	// Apply pagination với default limit để performance
	if filters.Limit > 0 {
		query = query.Limit(filters.Limit)
	} else {
		query = query.Limit(100) // Default limit để tránh performance issues
	}

	if filters.Offset > 0 {
		query = query.Offset(filters.Offset)
	}

	// Order by created_at DESC để show latest activities first
	query = query.Order("created_at DESC")

	var audits []*entities.AuditLog
	err := query.Find(&audits).Error
	return audits, err
}

// GetStatistics - Calculate audit statistics cho compliance reporting
// Provide metrics về audit activities trong time period specified
// Bao gồm: total records, action counts, resource type counts, top users
func (r *auditRepositoryImpl) GetStatistics(ctx context.Context, startTime, endTime time.Time) (*repositories.AuditStatistics, error) {
	var stats repositories.AuditStatistics

	// Đếm tổng số audit records trong time range
	err := r.db.WithContext(ctx).Model(&entities.AuditLog{}).
		Where("created_at BETWEEN ? AND ?", startTime, endTime).
		Count(&stats.TotalRecords).Error
	if err != nil {
		return nil, err
	}

	// Thống kê số lượng theo action type (CREATE, UPDATE, DELETE, etc.)
	var actionCounts []struct {
		Action string
		Count  int64
	}
	err = r.db.WithContext(ctx).Model(&entities.AuditLog{}).
		Select("action, COUNT(*) as count").
		Where("created_at BETWEEN ? AND ?", startTime, endTime).
		Group("action").Scan(&actionCounts).Error
	if err != nil {
		return nil, err
	}

	// Map action counts vào statistics structure
	stats.ActionCounts = make(map[string]int64)
	for _, ac := range actionCounts {
		stats.ActionCounts[ac.Action] = ac.Count
	}

	// Thống kê số lượng theo resource type (JOB, USER, ROLE, etc.)
	var resourceCounts []struct {
		ResourceType string
		Count        int64
	}
	err = r.db.WithContext(ctx).Model(&entities.AuditLog{}).
		Select("resource_type, COUNT(*) as count").
		Where("created_at BETWEEN ? AND ?", startTime, endTime).
		Group("resource_type").
		Scan(&resourceCounts).Error
	if err != nil {
		return nil, err
	}

	// Map resource type counts vào statistics structure
	stats.ResourceTypeCounts = make(map[string]int64)
	for _, rc := range resourceCounts {
		stats.ResourceTypeCounts[rc.ResourceType] = rc.Count
	}

	// Thống kê top users có nhiều activities nhất (top 10)
	var userCounts []struct {
		UserID string
		Count  int64
	}
	err = r.db.WithContext(ctx).Model(&entities.AuditLog{}).
		Select("user_id, COUNT(*) as count").
		Where("created_at BETWEEN ? AND ? AND user_id IS NOT NULL", startTime, endTime).
		Group("user_id").
		Order("count DESC").
		Limit(10). // Top 10 most active users
		Scan(&userCounts).Error
	if err != nil {
		return nil, err
	}

	// Map top users vào statistics structure
	stats.TopUsers = make(map[string]int64)
	for _, uc := range userCounts {
		stats.TopUsers[uc.UserID] = uc.Count
	}

	return &stats, nil
}

// CleanupOldRecords - Xóa các audit log records cũ hơn thời gian chỉ định
// Giúp manage database size và improve performance bằng cách remove old audit data
// Tuân thủ retention policies để compliance requirements
func (r *auditRepositoryImpl) CleanupOldRecords(ctx context.Context, olderThan time.Time) (int64, error) {
	result := r.db.WithContext(ctx).
		Where("created_at < ?", olderThan).
		Delete(&entities.AuditLog{})

	return result.RowsAffected, result.Error
}

// GetLastActivityByUser - Lấy audit log record mới nhất của user cụ thể
// Sử dụng để track recent user activity cho security monitoring và support purposes
func (r *auditRepositoryImpl) GetLastActivityByUser(ctx context.Context, userID uuid.UUID) (*entities.AuditLog, error) {
	var audit entities.AuditLog
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		First(&audit).Error

	if err != nil {
		return nil, err
	}
	return &audit, nil
}
