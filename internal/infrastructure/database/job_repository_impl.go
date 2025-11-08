package database

import (
	"context"
	"encoding/json"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// jobRepository - Concrete implementation của BackgroundJobRepository interface
// Cung cấp PostgreSQL-based data access cho background jobs với GORM ORM
type jobRepository struct {
	db *gorm.DB // GORM database instance với connection pooling
}

// NewJobRepository - Constructor để tạo job repository implementation
func NewJobRepository(db *gorm.DB) repositories.BackgroundJobRepository {
	return &jobRepository{db: db}
}

// Create - Tạo job mới trong database
// Input: job entity với all required fields populated
func (r *jobRepository) Create(ctx context.Context, job *entities.BackgroundJob) error {
	return r.db.WithContext(ctx).Create(job).Error
}

// GetByID - Lấy job theo ID với preloaded relationships
// Input: job UUID, Return: job entity với user information
func (r *jobRepository) GetByID(ctx context.Context, id uuid.UUID) (*entities.BackgroundJob, error) {
	var job entities.BackgroundJob
	err := r.db.WithContext(ctx).
		Preload("CreatedByUser"). // Load thông tin user tạo job
		First(&job, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// GetByName - Tìm job theo tên (unique constraint)
// Sử dụng cho validation job name uniqueness
func (r *jobRepository) GetByName(ctx context.Context, name string) (*entities.BackgroundJob, error) {
	var job entities.BackgroundJob
	err := r.db.WithContext(ctx).First(&job, "name = ?", name).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// Update - Cập nhật job entity trong database
// Save toàn bộ job fields vào database
func (r *jobRepository) Update(ctx context.Context, job *entities.BackgroundJob) error {
	return r.db.WithContext(ctx).Save(job).Error
}

// Delete - Xóa job theo ID
func (r *jobRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&entities.BackgroundJob{}, "id = ?", id).Error
}

// List - Lấy danh sách jobs với filtering và pagination
// Input: filter - criteria để filter jobs (status, type, created_by, etc.)
// Return: list of jobs, total count, error
func (r *jobRepository) List(ctx context.Context, filter repositories.JobFilter) ([]*entities.BackgroundJob, int64, error) {
	var jobs []*entities.BackgroundJob
	var total int64

	// Tạo base query với context
	query := r.db.WithContext(ctx).Model(&entities.BackgroundJob{})

	// Áp dụng các filters dựa trên JobFilter struct
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status) // Filter theo job status
	}
	if filter.JobType != nil {
		query = query.Where("job_type = ?", *filter.JobType) // Filter theo job type
	}
	if filter.CreatedBy != nil {
		query = query.Where("created_by = ?", *filter.CreatedBy) // Filter theo user creator
	}
	if filter.IsActive != nil {
		query = query.Where("is_active = ?", *filter.IsActive)
	}
	if filter.Search != "" {
		query = query.Where("name ILIKE ? OR description ILIKE ?", "%"+filter.Search+"%", "%"+filter.Search+"%")
	}

	// Count total records
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Get paginated results
	err := query.
		Preload("CreatedByUser").
		Limit(filter.Limit).
		Offset(filter.Offset).
		Order("created_at DESC").
		Find(&jobs).Error

	return jobs, total, err
}

// GetActiveJobs - Lấy tất cả jobs đang active và không running
// Sử dụng cho scheduler để tìm jobs cần được thực thi
func (r *jobRepository) GetActiveJobs(ctx context.Context) ([]*entities.BackgroundJob, error) {
	var jobs []*entities.BackgroundJob
	err := r.db.WithContext(ctx).
		Where("is_active = ? AND status != ?", true, entities.JobStatusRunning).
		Find(&jobs).Error
	return jobs, err
}

// GetJobsByUser - Lấy danh sách jobs theo user với pagination
// Sử dụng cho user dashboard và ownership filtering
func (r *jobRepository) GetJobsByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*entities.BackgroundJob, int64, error) {
	var jobs []*entities.BackgroundJob
	var total int64

	query := r.db.WithContext(ctx).Model(&entities.BackgroundJob{}).Where("created_by = ?", userID)

	// Đếm tổng số jobs của user cho pagination
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Retrieve jobs với pagination, sorted by newest first
	err := query.
		Preload("CreatedByUser").
		Limit(limit).
		Offset(offset).
		Order("created_at DESC").
		Find(&jobs).Error

	return jobs, total, err
}

// UpdateStatus - Cập nhật status của job cụ thể
// Efficient method để update chỉ status field
func (r *jobRepository) UpdateStatus(ctx context.Context, jobID uuid.UUID, status entities.JobStatus) error {
	return r.db.WithContext(ctx).
		Model(&entities.BackgroundJob{}).
		Where("id = ?", jobID).
		Update("status", status).Error
}

// UpdateLastExecution - Cập nhật thời điểm job được thực thi cuối cùng
// Sử dụng để track execution history và scheduling
func (r *jobRepository) UpdateLastExecution(ctx context.Context, jobID uuid.UUID, executedAt time.Time) error {
	return r.db.WithContext(ctx).
		Model(&entities.BackgroundJob{}).
		Where("id = ?", jobID).
		Update("last_executed_at", executedAt).Error
}

// UpdateNextExecution - Cập nhật thời điểm execution tiếp theo
// Sử dụng bởi scheduler để track scheduled execution times
func (r *jobRepository) UpdateNextExecution(ctx context.Context, jobID uuid.UUID, nextAt time.Time) error {
	return r.db.WithContext(ctx).
		Model(&entities.BackgroundJob{}).
		Where("id = ?", jobID).
		Update("next_execution_at", nextAt).Error
}

// CheckDuplicateJob - Kiểm tra job duplicate để prevent conflicting jobs
// Checks theo 2 criteria: duplicate name hoặc duplicate schedule+endpoint+inputData
// Sử dụng cho job creation và update validation
func (r *jobRepository) CheckDuplicateJob(ctx context.Context, name, schedule, endpoint string, inputData entities.JobData, excludeID *uuid.UUID) (bool, error) {
	// Check duplicate theo name trước (most strict constraint)
	nameQuery := r.db.WithContext(ctx).Model(&entities.BackgroundJob{}).Where("name = ?", name)
	if excludeID != nil {
		nameQuery = nameQuery.Where("id != ?", *excludeID) // Exclude current job khi update
	}
	var nameCount int64
	err := nameQuery.Count(&nameCount).Error
	if err != nil {
		return false, err
	}
	if nameCount > 0 {
		return true, nil // Found duplicate name
	}

	// Check duplicate theo combination (schedule + endpoint + input_data)
	comboQuery := r.db.WithContext(ctx).Model(&entities.BackgroundJob{}).
		Where("schedule = ? AND endpoint = ?", schedule, endpoint)

	// Handle JSON input_data comparison using PostgreSQL JSON operators
	if inputData != nil && len(inputData) > 0 {
		inputDataJSON, err := json.Marshal(inputData)
		if err != nil {
			return false, err
		}

		// So sánh JSON content using PostgreSQL jsonb operators
		comboQuery = comboQuery.Where("input_data::jsonb = ?::jsonb", string(inputDataJSON))
	} else {
		// Nếu không có input_data, check jobs với null hoặc empty input_data
		comboQuery = comboQuery.Where("(input_data IS NULL OR input_data::text = 'null' OR input_data::text = '{}')")
	}

	if excludeID != nil {
		comboQuery = comboQuery.Where("id != ?", *excludeID)
	}

	var comboCount int64
	err = comboQuery.Count(&comboCount).Error
	if err != nil {
		return false, err
	}

	return comboCount > 0, nil // Return true nếu tìm thấy duplicate combination
}
