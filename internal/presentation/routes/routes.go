// Package routes chứa cấu hình HTTP routing cho Background Job Service API
// Định nghĩa tất cả API endpoints với middleware chains và permission controls
package routes

import (
	"time"

	"background-job-service/internal/presentation/controllers"
	"background-job-service/internal/presentation/middleware"

	"github.com/gin-gonic/gin"
)

// SetupRoutes - Cấu hình tất cả API routes với middleware chains và permission controls
// Tham số:
// - r: Gin engine instance
// - Controllers: Tất cả HTTP controllers cho different domains
// - Middleware: Authentication, authorization, và protection middleware
func SetupRoutes(
	r *gin.Engine,
	authController *controllers.AuthController,
	jobController *controllers.JobController,
	userController *controllers.UserController,
	roleController *controllers.RoleController,
	auditController *controllers.AuditController,
	authMiddleware *middleware.AuthMiddleware,
	ownershipMiddleware *middleware.OwnershipMiddleware,
	jobProtectionMiddleware *middleware.JobProtectionMiddleware,
) {
	// Health check endpoint - Public access để monitoring system health
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"service": "background-job-service",
		})
	})

	// API v1 group - Versioned API endpoints cho backward compatibility
	v1 := r.Group("/api/v1")

	// Auth routes (public) - Authentication endpoints không cần authentication
	auth := v1.Group("/auth")
	{
		auth.POST("/login", authController.Login)                                     // User login với JWT token generation
		auth.POST("/register", authController.Register)                               // User registration với initial role assignment
		auth.GET("/profile", authMiddleware.RequireAuth(), authController.GetProfile) // Get current user profile (require authentication)
	}

	// Protected routes - Tất cả routes cần authentication
	protected := v1.Group("")
	protected.Use(authMiddleware.RequireAuth())

	// Job routes với ownership và protection middleware
	jobs := protected.Group("/jobs")
	{
		// Apply ownership filtering cho listing (users xem only their jobs, admins xem all)
		jobs.GET("",
			authMiddleware.RequirePermission("jobs", "read"),
			ownershipMiddleware.RequireJobOwnershipForListing(),
			jobController.ListJobs)

		jobs.POST("", authMiddleware.RequirePermission("jobs", "create"), jobController.CreateJob)

		// Apply ownership check cho individual job operations
		jobs.GET("/:id",
			authMiddleware.RequirePermission("jobs", "read"),
			ownershipMiddleware.RequireJobOwnership(),
			jobController.GetJob)

		// Prevent modification of running jobs and ensure ownership
		jobs.PUT("/:id",
			authMiddleware.RequirePermission("jobs", "update"),
			ownershipMiddleware.RequireJobOwnership(),
			jobProtectionMiddleware.PreventRunningJobModification(),
			jobController.UpdateJob)

		// Prevent deletion of running jobs and ensure ownership
		jobs.DELETE("/:id",
			authMiddleware.RequirePermission("jobs", "delete"),
			ownershipMiddleware.RequireJobOwnership(),
			jobProtectionMiddleware.PreventRunningJobModification(),
			jobController.DeleteJob)

		// Manual execution with ownership check
		jobs.POST("/:id/execute",
			authMiddleware.RequirePermission("jobs", "execute"),
			ownershipMiddleware.RequireJobOwnership(),
			jobController.ExecuteJob)

		// Job executions with ownership check
		jobs.GET("/:id/executions",
			authMiddleware.RequirePermission("executions", "read"),
			ownershipMiddleware.RequireJobOwnership(),
			jobController.GetJobExecutions)
	}
	// Audit routes
	audit := protected.Group("/audit")
	{
		audit.GET("/logs", authMiddleware.RequirePermission("audit", "read"), auditController.GetAuditLogs)
		audit.GET("/statistics", authMiddleware.RequirePermission("audit", "read"), auditController.GetAuditStatistics)
		audit.POST("/cleanup", authMiddleware.RequirePermission("audit", "delete"), auditController.CleanupAuditLogs)
	}

	// User routes
	users := protected.Group("/users")
	{
		users.GET("", authMiddleware.RequirePermission("users", "read"), userController.ListUsers)
		users.POST("", authMiddleware.RequirePermission("users", "create"), userController.CreateUser)
		users.GET("/:id", authMiddleware.RequirePermission("users", "read"), userController.GetUser)
		users.PUT("/:id", authMiddleware.RequirePermission("users", "update"), userController.UpdateUser)
		users.DELETE("/:id", authMiddleware.RequirePermission("users", "delete"), userController.DeleteUser)
	}

	// Role routes
	roles := protected.Group("/roles")
	{
		roles.GET("", authMiddleware.RequirePermission("roles", "read"), roleController.ListRoles)
		roles.POST("", authMiddleware.RequirePermission("roles", "create"), roleController.CreateRole)
		roles.GET("/:id", authMiddleware.RequirePermission("roles", "read"), roleController.GetRole)
		roles.PUT("/:id", authMiddleware.RequirePermission("roles", "update"), roleController.UpdateRole)
		roles.DELETE("/:id", authMiddleware.RequirePermission("roles", "delete"), roleController.DeleteRole)
	}
	// Monitoring and statistics routes (accessible to all authenticated users)
	monitoring := protected.Group("/monitoring")
	{
		monitoring.GET("/stats", jobController.GetJobStatistics)
		monitoring.GET("/running-jobs", jobController.GetRunningJobs)
		monitoring.GET("/health", func(c *gin.Context) {
			c.JSON(200, gin.H{
				"status":    "healthy",
				"timestamp": time.Now(),
				"service":   "background-job-service",
			})
		})
	}

	// Debug routes (only in development)
	if gin.Mode() == gin.DebugMode {
		debug := v1.Group("/debug")
		{
			debug.GET("/jobs/all", authMiddleware.RequireAuth(), jobController.ListJobs)
			debug.GET("/scheduler/status", authMiddleware.RequireAuth(), func(c *gin.Context) {
				c.JSON(200, gin.H{
					"scheduler_active": true,
					"timestamp":        time.Now(),
				})
			})
		}
	}
}
