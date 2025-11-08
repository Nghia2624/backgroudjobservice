package database

import (
	"fmt"
	"log"

	"background-job-service/internal/domain/entities"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PostgresDB - Wrapper struct cho GORM database connection
// Cung cấp centralized database access với connection pooling và migration
type PostgresDB struct {
	DB *gorm.DB // GORM database instance với all configured features
}

// NewPostgresDB - Constructor để tạo PostgreSQL database connection
// Cấu hình connection pooling, logging và auto-migration
// Input: databaseURL - PostgreSQL connection string
// Return: Configured PostgresDB instance với migrated schema
func NewPostgresDB(databaseURL string) (*PostgresDB, error) {
	// Khởi tạo GORM connection với PostgreSQL driver
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info), // Enable SQL query logging
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Lấy underlying sql.DB để cấu hình connection pool
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// Cấu hình connection pool settings cho performance optimization
	sqlDB.SetMaxIdleConns(10)   // Maximum idle connections trong pool
	sqlDB.SetMaxOpenConns(100)  // Maximum open connections tới database
	sqlDB.SetConnMaxLifetime(0) // Connections không bao giờ expire (reuse indefinitely)

	// Auto migrate tất cả database tables theo entity definitions
	err = db.AutoMigrate(
		&entities.Role{},           // User roles table
		&entities.Permission{},     // Permissions table
		&entities.RolePermission{}, // Role-Permission mapping table
		&entities.User{},           // Users table với authentication data
		&entities.BackgroundJob{},  // Main jobs table với scheduling info
		&entities.JobExecution{},   // Job execution tracking table
		&entities.JobLog{},         // Detailed job execution logs
		&entities.AuditLog{},       // System audit trail table
	)
	if err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}

	// Add indexes for better performance
	err = addIndexes(db)
	if err != nil {
		log.Printf("Warning: failed to add some indexes: %v", err)
	}

	// Seed initial data
	err = seedInitialData(db)
	if err != nil {
		log.Printf("Warning: failed to seed initial data: %v", err)
	}

	return &PostgresDB{DB: db}, nil
}

func addIndexes(db *gorm.DB) error {
	// Add composite indexes for better query performance
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_background_jobs_status_active ON background_jobs(status, is_active)",
		"CREATE INDEX IF NOT EXISTS idx_background_jobs_created_by ON background_jobs(created_by)",
		"CREATE INDEX IF NOT EXISTS idx_background_jobs_next_execution ON background_jobs(next_execution_at) WHERE is_active = true",
		"CREATE INDEX IF NOT EXISTS idx_job_executions_job_status ON job_executions(job_id, status)",
		"CREATE INDEX IF NOT EXISTS idx_job_executions_started_at ON job_executions(started_at)",
		"CREATE INDEX IF NOT EXISTS idx_job_logs_execution_level ON job_logs(execution_id, level)",
		"CREATE INDEX IF NOT EXISTS idx_job_logs_timestamp ON job_logs(timestamp)",
		"CREATE INDEX IF NOT EXISTS idx_users_username_active ON users(username) WHERE is_active = true",
		"CREATE INDEX IF NOT EXISTS idx_users_email_active ON users(email) WHERE is_active = true",
	}

	for _, index := range indexes {
		if err := db.Exec(index).Error; err != nil {
			log.Printf("Failed to create index: %s, error: %v", index, err)
		}
	}

	return nil
}

func seedInitialData(db *gorm.DB) error {
	// Create default roles
	roles := []entities.Role{
		{
			Name:        "admin",
			Description: "System Administrator with full access",
			IsActive:    true,
		},
		{
			Name:        "user",
			Description: "Regular user with limited access",
			IsActive:    true,
		},
		{
			Name:        "viewer",
			Description: "View-only access",
			IsActive:    true,
		},
	}

	for _, role := range roles {
		var existingRole entities.Role
		if err := db.Where("name = ?", role.Name).First(&existingRole).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				if err := db.Create(&role).Error; err != nil {
					return fmt.Errorf("failed to create role %s: %w", role.Name, err)
				}
			}
		}
	}

	// Create default permissions
	permissions := []entities.Permission{
		{Name: "jobs.create", Resource: "jobs", Action: "create", Description: "Create background jobs"},
		{Name: "jobs.read", Resource: "jobs", Action: "read", Description: "View background jobs"},
		{Name: "jobs.update", Resource: "jobs", Action: "update", Description: "Update background jobs"},
		{Name: "jobs.delete", Resource: "jobs", Action: "delete", Description: "Delete background jobs"},
		{Name: "jobs.execute", Resource: "jobs", Action: "execute", Description: "Execute background jobs"},
		{Name: "users.create", Resource: "users", Action: "create", Description: "Create users"},
		{Name: "users.read", Resource: "users", Action: "read", Description: "View users"},
		{Name: "users.update", Resource: "users", Action: "update", Description: "Update users"},
		{Name: "users.delete", Resource: "users", Action: "delete", Description: "Delete users"},
		{Name: "roles.create", Resource: "roles", Action: "create", Description: "Create roles"},
		{Name: "roles.read", Resource: "roles", Action: "read", Description: "View roles"},
		{Name: "roles.update", Resource: "roles", Action: "update", Description: "Update roles"},
		{Name: "roles.delete", Resource: "roles", Action: "delete", Description: "Delete roles"},
		{Name: "executions.read", Resource: "executions", Action: "read", Description: "View job executions"},
		{Name: "logs.read", Resource: "logs", Action: "read", Description: "View job logs"},
	}

	for _, permission := range permissions {
		var existingPermission entities.Permission
		if err := db.Where("name = ?", permission.Name).First(&existingPermission).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				if err := db.Create(&permission).Error; err != nil {
					return fmt.Errorf("failed to create permission %s: %w", permission.Name, err)
				}
			}
		}
	}

	// Assign all permissions to admin role
	var adminRole entities.Role
	if err := db.Where("name = ?", "admin").First(&adminRole).Error; err == nil {
		var allPermissions []entities.Permission
		db.Find(&allPermissions)

		for _, permission := range allPermissions {
			var existing entities.RolePermission
			if err := db.Where("role_id = ? AND permission_id = ?", adminRole.ID, permission.ID).First(&existing).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					rolePermission := entities.RolePermission{
						RoleID:       adminRole.ID,
						PermissionID: permission.ID,
					}
					db.Create(&rolePermission)
				}
			}
		}
	}

	// Assign basic permissions to user role
	var userRole entities.Role
	if err := db.Where("name = ?", "user").First(&userRole).Error; err == nil {
		userPermissions := []string{"jobs.create", "jobs.read", "jobs.update", "jobs.delete", "executions.read", "logs.read"}

		for _, permName := range userPermissions {
			var permission entities.Permission
			if err := db.Where("name = ?", permName).First(&permission).Error; err == nil {
				var existing entities.RolePermission
				if err := db.Where("role_id = ? AND permission_id = ?", userRole.ID, permission.ID).First(&existing).Error; err != nil {
					if err == gorm.ErrRecordNotFound {
						rolePermission := entities.RolePermission{
							RoleID:       userRole.ID,
							PermissionID: permission.ID,
						}
						db.Create(&rolePermission)
					}
				}
			}
		}
	}

	// Assign read permissions to viewer role
	var viewerRole entities.Role
	if err := db.Where("name = ?", "viewer").First(&viewerRole).Error; err == nil {
		viewerPermissions := []string{"jobs.read", "executions.read", "logs.read"}

		for _, permName := range viewerPermissions {
			var permission entities.Permission
			if err := db.Where("name = ?", permName).First(&permission).Error; err == nil {
				var existing entities.RolePermission
				if err := db.Where("role_id = ? AND permission_id = ?", viewerRole.ID, permission.ID).First(&existing).Error; err != nil {
					if err == gorm.ErrRecordNotFound {
						rolePermission := entities.RolePermission{
							RoleID:       viewerRole.ID,
							PermissionID: permission.ID,
						}
						db.Create(&rolePermission)
					}
				}
			}
		}
	}

	return nil
}

func (p *PostgresDB) Close() error {
	sqlDB, err := p.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func (p *PostgresDB) GetDB() *gorm.DB {
	return p.DB
}
