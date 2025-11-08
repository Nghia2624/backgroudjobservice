// Package services chứa các domain services cho cross-cutting concerns
package services

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"
	"background-job-service/internal/infrastructure/logger"
)

// AuditService - Interface định nghĩa các operations cho system-wide audit logging
// Cung cấp comprehensive audit trail cho tất cả user và system activities
type AuditService interface {
	// LogAction - Ghi log audit cho một action cụ thể
	// Capture user action, resource affected, metadata và context information
	LogAction(ctx context.Context, userID *uuid.UUID, action entities.AuditAction, resourceType entities.AuditResourceType, resourceID *uuid.UUID, metadata map[string]interface{}, ipAddress, userAgent string) error

	// GetAuditLogs - Lấy audit logs với filtering criteria
	GetAuditLogs(ctx context.Context, filters repositories.AuditFilters) ([]*entities.AuditLog, error)

	// GetStatistics - Lấy thống kê audit logs cho monitoring và compliance
	GetStatistics(ctx context.Context, startTime, endTime time.Time) (*repositories.AuditStatistics, error)

	// CleanupOldLogs - Dọn dẹp audit logs cũ theo retention policy
	CleanupOldLogs(ctx context.Context, retentionDays int) (int64, error)
}

// auditService - Concrete implementation của AuditService interface
type auditService struct {
	auditRepo repositories.AuditRepository // Repository để persist audit logs
	logger    logger.Logger                // Logger để ghi application logs
}

// NewAuditService - Constructor tạo AuditService mới
// Khởi tạo service với audit repository và logger dependencies
func NewAuditService(auditRepo repositories.AuditRepository, logger logger.Logger) AuditService {
	return &auditService{
		auditRepo: auditRepo,
		logger:    logger,
	}
}

func (s *auditService) LogAction(ctx context.Context, userID *uuid.UUID, action entities.AuditAction, resourceType entities.AuditResourceType, resourceID *uuid.UUID, metadata map[string]interface{}, ipAddress, userAgent string) error {
	auditLog := &entities.AuditLog{
		ID:           uuid.New(),
		UserID:       userID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Metadata:     metadata,
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		CreatedAt:    time.Now(),
	}

	err := s.auditRepo.Create(ctx, auditLog)
	if err != nil {
		s.logger.Error("Failed to create audit log",
			zap.String("action", string(action)),
			zap.String("resource_type", string(resourceType)),
			zap.String("ip_address", ipAddress),
			zap.Error(err))
		return err
	}

	s.logger.Info("Audit log created",
		zap.String("audit_id", auditLog.ID.String()),
		zap.String("action", string(action)),
		zap.String("resource_type", string(resourceType)),
		zap.String("ip_address", ipAddress))

	return nil
}

func (s *auditService) GetAuditLogs(ctx context.Context, filters repositories.AuditFilters) ([]*entities.AuditLog, error) {
	logs, err := s.auditRepo.FindByFilters(ctx, filters)
	if err != nil {
		s.logger.Error("Failed to retrieve audit logs", zap.Error(err))
		return nil, err
	}

	s.logger.Info("Retrieved audit logs",
		zap.Int("count", len(logs)))

	return logs, nil
}

func (s *auditService) GetStatistics(ctx context.Context, startTime, endTime time.Time) (*repositories.AuditStatistics, error) {
	stats, err := s.auditRepo.GetStatistics(ctx, startTime, endTime)
	if err != nil {
		s.logger.Error("Failed to retrieve audit statistics",
			zap.Time("start_time", startTime),
			zap.Time("end_time", endTime),
			zap.Error(err))
		return nil, err
	}

	s.logger.Info("Retrieved audit statistics",
		zap.Time("start_time", startTime),
		zap.Time("end_time", endTime),
		zap.Int64("total_records", stats.TotalRecords))

	return stats, nil
}

func (s *auditService) CleanupOldLogs(ctx context.Context, retentionDays int) (int64, error) {
	cutoffTime := time.Now().AddDate(0, 0, -retentionDays)

	deletedCount, err := s.auditRepo.CleanupOldRecords(ctx, cutoffTime)
	if err != nil {
		s.logger.Error("Failed to cleanup old audit logs",
			zap.Time("cutoff_time", cutoffTime),
			zap.Error(err))
		return 0, err
	}

	s.logger.Info("Cleaned up old audit logs",
		zap.Time("cutoff_time", cutoffTime),
		zap.Int64("deleted_count", deletedCount))

	return deletedCount, nil
}
