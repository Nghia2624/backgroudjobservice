// Package database chứa implementations của database repositories
// File này implement JobExecutionRepository interface để quản lý job executions trong PostgreSQL
package database

import (
	"context"
	"database/sql"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// jobExecutionRepository - Implementation của JobExecutionRepository interface
// Quản lý job execution records, tracking, và performance metrics trong PostgreSQL
type jobExecutionRepository struct {
	db *gorm.DB // GORM database connection
}

// NewJobExecutionRepository - Constructor tạo job execution repository implementation
// Khởi tạo repository với GORM database connection để quản lý job execution data
func NewJobExecutionRepository(db *gorm.DB) repositories.JobExecutionRepository {
	return &jobExecutionRepository{db: db}
}

// Create - Tạo job execution record mới trong database
// Lưu trữ thông tin về việc thực thi job bao gồm status, timing, result data
func (r *jobExecutionRepository) Create(ctx context.Context, execution *entities.JobExecution) error {
	return r.db.WithContext(ctx).Create(execution).Error
}

// GetByID - Lấy job execution theo ID với job information
// Sử dụng eager loading để load related job data cho complete information
func (r *jobExecutionRepository) GetByID(ctx context.Context, id uuid.UUID) (*entities.JobExecution, error) {
	var execution entities.JobExecution
	err := r.db.WithContext(ctx).Preload("Job").First(&execution, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &execution, nil
}

// Update - Cập nhật job execution record trong database
// Sử dụng để update status, completion time, result data sau khi job execution
func (r *jobExecutionRepository) Update(ctx context.Context, execution *entities.JobExecution) error {
	return r.db.WithContext(ctx).Save(execution).Error
}

// Delete - Xóa job execution record khỏi database
// Sử dụng cho cleanup old execution data hoặc administrative purposes
func (r *jobExecutionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&entities.JobExecution{}, "id = ?", id).Error
}

// GetByJobID - Lấy execution history của job cụ thể với pagination
// Return execution records sorted by creation time (newest first) cho job monitoring
func (r *jobExecutionRepository) GetByJobID(ctx context.Context, jobID uuid.UUID, limit, offset int) ([]*entities.JobExecution, int64, error) {
	var executions []*entities.JobExecution
	var total int64

	// Đếm tổng số execution records cho pagination metadata
	if err := r.db.WithContext(ctx).Model(&entities.JobExecution{}).Where("job_id = ?", jobID).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Retrieve executions với pagination, sorted by newest first
	err := r.db.WithContext(ctx).
		Where("job_id = ?", jobID).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&executions).Error

	return executions, total, err
}

// GetRunningExecutions - Lấy tất cả job executions đang running
// Sử dụng cho monitoring, system health checks, và preventing duplicate executions
func (r *jobExecutionRepository) GetRunningExecutions(ctx context.Context) ([]*entities.JobExecution, error) {
	var executions []*entities.JobExecution
	err := r.db.WithContext(ctx).
		Preload("Job"). // Eager load job details cho complete information
		Where("status = ?", entities.JobStatusRunning).
		Find(&executions).Error

	return executions, err
}

// GetStuckExecutions - Lấy tất cả job executions bị stuck (chạy quá thời gian timeout)
// Sử dụng cho scheduler recovery và health monitoring
func (r *jobExecutionRepository) GetStuckExecutions(ctx context.Context, stuckTimeout time.Duration) ([]*entities.JobExecution, error) {
	var executions []*entities.JobExecution

	// Calculate cutoff time - executions started before this time are considered stuck
	cutoffTime := time.Now().Add(-stuckTimeout)

	err := r.db.WithContext(ctx).
		Preload("Job"). // Eager load job details cho complete information
		Where("status = ? AND started_at < ? AND started_at IS NOT NULL", entities.JobStatusRunning, cutoffTime).
		Find(&executions).Error

	return executions, err
}

// UpdateStatus - Cập nhật status của job execution cụ thể
// Efficient method để update chỉ status field without full record update
func (r *jobExecutionRepository) UpdateStatus(ctx context.Context, executionID uuid.UUID, status entities.JobStatus) error {
	return r.db.WithContext(ctx).
		Model(&entities.JobExecution{}).
		Where("id = ?", executionID).
		Update("status", status).Error
}

// GetExecutionStats - Calculate execution statistics cho job trong time range
// Provide metrics về job performance, success rate, execution patterns
func (r *jobExecutionRepository) GetExecutionStats(ctx context.Context, jobID uuid.UUID, from, to time.Time) (*repositories.ExecutionStats, error) {
	var stats repositories.ExecutionStats

	// Đếm tổng số executions trong time range
	if err := r.db.WithContext(ctx).
		Model(&entities.JobExecution{}).
		Where("job_id = ? AND created_at BETWEEN ? AND ?", jobID, from, to).
		Count(&stats.TotalExecutions).Error; err != nil {
		return nil, err
	}

	// Đếm số successful executions để calculate success rate
	if err := r.db.WithContext(ctx).
		Model(&entities.JobExecution{}).
		Where("job_id = ? AND status = ? AND created_at BETWEEN ? AND ?", jobID, entities.JobStatusCompleted, from, to).
		Count(&stats.SuccessfulRuns).Error; err != nil {
		return nil, err
	}

	// Đếm số failed executions cho error rate analysis
	if err := r.db.WithContext(ctx).
		Model(&entities.JobExecution{}).
		Where("job_id = ? AND status = ? AND created_at BETWEEN ? AND ?", jobID, entities.JobStatusFailed, from, to).
		Count(&stats.FailedRuns).Error; err != nil {
		return nil, err
	}

	// Get average duration (excluding failed jobs)
	var avgDuration *int64
	if err := r.db.WithContext(ctx).
		Model(&entities.JobExecution{}).
		Select("AVG(duration)").
		Where("job_id = ? AND status = ? AND duration IS NOT NULL AND created_at BETWEEN ? AND ?",
			jobID, entities.JobStatusCompleted, from, to).
		Scan(&avgDuration).Error; err != nil {
		return nil, err
	}

	if avgDuration != nil {
		stats.AverageDuration = *avgDuration
	}

	// Get last execution time
	var lastExecution entities.JobExecution
	if err := r.db.WithContext(ctx).
		Where("job_id = ? AND created_at BETWEEN ? AND ?", jobID, from, to).
		Order("created_at DESC").
		First(&lastExecution).Error; err == nil {
		stats.LastExecutionAt = &lastExecution.CreatedAt
	}

	// Calculate success rate
	if stats.TotalExecutions > 0 {
		stats.SuccessRate = float64(stats.SuccessfulRuns) / float64(stats.TotalExecutions) * 100
	}

	return &stats, nil
}

// jobLogRepository - Implementation của JobLogRepository interface
// Quản lý job execution logs để detailed monitoring và debugging
type jobLogRepository struct {
	db *gorm.DB // GORM database connection
}

// NewJobLogRepository - Constructor tạo job log repository implementation
// Khởi tạo repository với GORM connection để quản lý job execution logs
func NewJobLogRepository(db *gorm.DB) repositories.JobLogRepository {
	return &jobLogRepository{db: db}
}

// Create - Tạo job log entry mới trong database
// Lưu trữ log messages, errors, debug info từ job execution process
func (r *jobLogRepository) Create(ctx context.Context, log *entities.JobLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

// GetByExecutionID - Lấy logs của specific job execution với pagination
// Return logs sorted by timestamp để chronological view của execution process
func (r *jobLogRepository) GetByExecutionID(ctx context.Context, executionID uuid.UUID, limit, offset int) ([]*entities.JobLog, int64, error) {
	var logs []*entities.JobLog
	var total int64

	// Đếm tổng số log entries cho pagination metadata
	if err := r.db.WithContext(ctx).Model(&entities.JobLog{}).Where("execution_id = ?", executionID).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Retrieve logs với pagination, sorted by timestamp ASC để chronological order
	err := r.db.WithContext(ctx).
		Where("execution_id = ?", executionID).
		Order("timestamp ASC").
		Limit(limit).
		Offset(offset).
		Find(&logs).Error

	return logs, total, err
}

// DeleteOldLogs - Xóa old log entries để manage database size
// Clean up logs older than specified timestamp để performance optimization
func (r *jobLogRepository) DeleteOldLogs(ctx context.Context, olderThan time.Time) error {
	return r.db.WithContext(ctx).
		Where("timestamp < ?", olderThan).
		Delete(&entities.JobLog{}).Error
}

// GetLogsByLevel - Lấy logs theo level cụ thể (ERROR, WARN, INFO, DEBUG)
// Sử dụng cho filtering logs theo severity level cho debugging và monitoring
func (r *jobLogRepository) GetLogsByLevel(ctx context.Context, executionID uuid.UUID, level string) ([]*entities.JobLog, error) {
	var logs []*entities.JobLog
	err := r.db.WithContext(ctx).
		Where("execution_id = ? AND level = ?", executionID, level).
		Order("timestamp ASC").
		Find(&logs).Error
	return logs, err
}

// GetStatistics - Calculate comprehensive execution statistics cho system monitoring
// Provide metrics về total executions, success/failure rates, average execution time
// Sử dụng cho dashboard reporting và performance analysis
func (r *jobExecutionRepository) GetStatistics(ctx context.Context, startTime, endTime time.Time) (*repositories.ExecutionStatistics, error) {
	var stats repositories.ExecutionStatistics

	// Đếm tổng số executions trong time range specified
	err := r.db.WithContext(ctx).Model(&entities.JobExecution{}).
		Where("created_at BETWEEN ? AND ?", startTime, endTime).
		Count(&stats.TotalExecutions).Error
	if err != nil {
		return nil, err
	}

	// Đếm số successful executions để calculate success rate
	err = r.db.WithContext(ctx).Model(&entities.JobExecution{}).
		Where("created_at BETWEEN ? AND ? AND status = ?", startTime, endTime, entities.JobStatusCompleted).
		Count(&stats.SuccessfulExecutions).Error
	if err != nil {
		return nil, err
	}

	// Đếm số failed executions để calculate error rate
	err = r.db.WithContext(ctx).Model(&entities.JobExecution{}).
		Where("created_at BETWEEN ? AND ? AND status = ?", startTime, endTime, entities.JobStatusFailed).
		Count(&stats.FailedExecutions).Error
	if err != nil {
		return nil, err
	}

	// Calculate average execution time (chỉ tính cho completed executions)
	var avgDuration sql.NullFloat64
	err = r.db.WithContext(ctx).Model(&entities.JobExecution{}).
		Select("AVG(duration)").
		Where("created_at BETWEEN ? AND ? AND status = ? AND duration IS NOT NULL", startTime, endTime, entities.JobStatusCompleted).
		Scan(&avgDuration).Error
	if err != nil {
		return nil, err
	}

	// Set average execution time nếu có data
	if avgDuration.Valid {
		stats.AverageExecutionTime = int64(avgDuration.Float64)
	}

	return &stats, nil
}
