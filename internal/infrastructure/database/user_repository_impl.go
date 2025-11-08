// Package database chứa concrete implementations của repository interfaces sử dụng PostgreSQL
package database

import (
	"context"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// userRepository - Concrete implementation của UserRepository interface
// Cung cấp PostgreSQL-based data access cho users với GORM ORM
type userRepository struct {
	db *gorm.DB // GORM database instance với connection pooling
}

// NewUserRepository - Constructor để tạo user repository implementation
func NewUserRepository(db *gorm.DB) repositories.UserRepository {
	return &userRepository{db: db}
}

// Create - Tạo user mới trong database
// Input: user entity với password đã được hash
func (r *userRepository) Create(ctx context.Context, user *entities.User) error {
	return r.db.WithContext(ctx).Create(user).Error
}

// GetByID - Lấy user theo ID với preloaded role information
// Sử dụng cho authentication và profile operations
func (r *userRepository) GetByID(ctx context.Context, id uuid.UUID) (*entities.User, error) {
	var user entities.User
	err := r.db.WithContext(ctx).Preload("Role").First(&user, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetByUsername - Lấy user theo username cho authentication
// Preload role để support RBAC authorization
func (r *userRepository) GetByUsername(ctx context.Context, username string) (*entities.User, error) {
	var user entities.User
	err := r.db.WithContext(ctx).Preload("Role").First(&user, "username = ?", username).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetByEmail - Lấy user theo email cho validation và recovery
// Sử dụng trong registration để check email uniqueness
func (r *userRepository) GetByEmail(ctx context.Context, email string) (*entities.User, error) {
	var user entities.User
	err := r.db.WithContext(ctx).Preload("Role").First(&user, "email = ?", email).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) Update(ctx context.Context, user *entities.User) error {
	return r.db.WithContext(ctx).Save(user).Error
}

func (r *userRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&entities.User{}, "id = ?", id).Error
}

func (r *userRepository) List(ctx context.Context, limit, offset int) ([]*entities.User, int64, error) {
	var users []*entities.User
	var total int64

	// Count total records
	if err := r.db.WithContext(ctx).Model(&entities.User{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Get paginated results
	err := r.db.WithContext(ctx).Preload("Role").
		Limit(limit).
		Offset(offset).
		Order("created_at DESC").
		Find(&users).Error

	return users, total, err
}

func (r *userRepository) Search(ctx context.Context, search string, limit, offset int) ([]*entities.User, int64, error) {
	var users []*entities.User
	var total int64

	query := r.db.WithContext(ctx).Model(&entities.User{})

	if search != "" {
		searchPattern := "%" + search + "%"
		query = query.Where("username ILIKE ? OR email ILIKE ? OR full_name ILIKE ?",
			searchPattern, searchPattern, searchPattern)
	}

	// Count total records with search
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Get paginated results with search
	err := query.Preload("Role").
		Limit(limit).
		Offset(offset).
		Order("created_at DESC").
		Find(&users).Error

	return users, total, err
}
