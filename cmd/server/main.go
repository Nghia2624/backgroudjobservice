package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"background-job-service/internal/config"
	"background-job-service/internal/domain/services"
	"background-job-service/internal/domain/usecases"
	"background-job-service/internal/infrastructure/database"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/infrastructure/redis"
	"background-job-service/internal/infrastructure/scheduler"
	"background-job-service/internal/presentation/controllers"
	"background-job-service/internal/presentation/middleware"
	"background-job-service/internal/presentation/routes"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func main() {
	// Tải cấu hình ứng dụng từ environment variables hoặc config files
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Failed to load configuration:", err)
	}

	// Khởi tạo logger để ghi log toàn bộ ứng dụng
	appLogger, err := logger.NewLogger(cfg.Logger.Level, cfg.Logger.File)
	if err != nil {
		log.Fatal("Failed to initialize logger:", err)
	}
	defer appLogger.Sync()
	appLogger.Info("Starting Background Job Service") // Khởi tạo kết nối database PostgreSQL với logic retry (thử lại 5 lần)
	var db *database.PostgresDB
	maxRetries := 5
	for i := 0; i < maxRetries; i++ {
		appLogger.Info("Attempting to connect to database", zap.Int("attempt", i+1))
		db, err = database.NewPostgresDB(cfg.Database.URL)
		if err == nil {
			break
		}
		if i == maxRetries-1 {
			appLogger.Fatal("Failed to connect to database after retries", zap.String("error", err.Error()))
		}
		appLogger.Warn("Database connection failed, retrying", zap.String("error", err.Error()))
		time.Sleep(time.Duration(i+1) * 2 * time.Second)
	}
	appLogger.Info("Successfully connected to database")

	// Khởi tạo kết nối Redis cache để lưu trữ tạm thời
	redisCache, err := redis.NewRedisCache(cfg.Redis.URL)
	if err != nil {
		appLogger.Fatal("Failed to connect to Redis", zap.String("error", err.Error()))
	}
	defer redisCache.Close()
	// Khởi tạo các Repository layer để tương tác với database
	userRepo := database.NewUserRepository(db.GetDB())
	roleRepo := database.NewRoleRepository(db.GetDB())
	jobRepo := database.NewJobRepository(db.GetDB())
	executionRepo := database.NewJobExecutionRepository(db.GetDB())
	logRepo := database.NewJobLogRepository(db.GetDB())
	auditRepo := database.NewAuditRepository(db.GetDB())

	// Khởi tạo các Service layer chứa business logic
	auditService := services.NewAuditService(auditRepo, *appLogger)
	permissionService := services.NewPermissionService(roleRepo)

	// Khởi tạo các Use Case layer orchestrating business logic
	userUseCase := usecases.NewUserUseCase(userRepo, roleRepo)

	// Khởi tạo Job Executor và Scheduler để xử lý background jobs
	jobExecutor := scheduler.NewHTTPJobExecutor(appLogger)
	jobScheduler := scheduler.NewScheduler(
		jobRepo,
		executionRepo,
		logRepo,
		redisCache, appLogger,
		jobExecutor,
	)

	// Khởi tạo Job Use Case với scheduler và logger
	jobUseCase := usecases.NewJobUseCase(jobRepo, executionRepo, jobScheduler, appLogger)
	// Khởi tạo các Middleware để xử lý authentication, authorization, security
	authMiddleware := middleware.NewAuthMiddleware(cfg.JWT.Secret, appLogger, permissionService)
	ownershipMiddleware := middleware.NewOwnershipMiddleware(jobUseCase, appLogger)
	jobProtectionMiddleware := middleware.NewJobProtectionMiddleware(jobUseCase, appLogger)

	// Khởi tạo các Controller để xử lý HTTP requests
	authController := controllers.NewAuthController(userUseCase, authMiddleware, auditService, appLogger)
	jobController := controllers.NewJobController(jobUseCase, jobScheduler, auditService, appLogger)
	userController := controllers.NewUserController(userUseCase, auditService, appLogger)
	roleController := controllers.NewRoleController(userUseCase, auditService, appLogger)
	auditController := controllers.NewAuditController(auditService, appLogger)
	// Cấu hình Gin router (framework HTTP)
	if cfg.Logger.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	// Thêm các middleware toàn cục cho tất cả routes
	router.Use(middleware.LoggingMiddleware(appLogger)) // Log tất cả requests
	router.Use(middleware.CORSMiddleware())             // Xử lý CORS
	router.Use(middleware.SecurityHeadersMiddleware())  // Thêm security headers
	router.Use(middleware.ErrorHandlingMiddleware())    // Xử lý lỗi toàn cục

	// Cấu hình tất cả routes với controllers và middleware
	routes.SetupRoutes(
		router,
		authController,
		jobController,
		userController,
		roleController,
		auditController,
		authMiddleware,
		ownershipMiddleware,
		jobProtectionMiddleware,
	)
	// Bắt đầu Background Job Scheduler
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := jobScheduler.Start(ctx); err != nil {
		appLogger.Fatal("Failed to start scheduler", zap.String("error", err.Error()))
	}

	// Tạo HTTP server với các cấu hình timeout
	server := &http.Server{
		Addr:         ":" + cfg.Server.Port,
		Handler:      router,
		ReadTimeout:  30 * time.Second,  // Timeout đọc request
		WriteTimeout: 30 * time.Second,  // Timeout ghi response
		IdleTimeout:  120 * time.Second, // Timeout khi connection idle
	}

	// Chạy server trong goroutine riêng
	go func() {
		appLogger.Info("Starting HTTP server", zap.String("port", cfg.Server.Port))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			appLogger.Fatal("Failed to start server", zap.String("error", err.Error()))
		}
	}()

	// Chờ signal để graceful shutdown (Ctrl+C hoặc SIGTERM)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")

	// Dừng scheduler trước
	jobScheduler.Stop()

	// Shutdown server với timeout 30 giây
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		appLogger.Error("Server forced to shutdown", zap.String("error", err.Error()))
	}

	appLogger.Info("Server stopped")
}
