package routes

import (
	"time"

	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/handlers"
	"github.com/hashemiw/BazarakBackend/internal/middleware"
	"github.com/hashemiw/BazarakBackend/internal/models"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func Register(r *gin.Engine, db *gorm.DB, cfg *config.Config) {
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.FrontendURL},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	authHandler := handlers.AuthHandler{DB: db, Secret: cfg.JWTSecret}
	userHandler := handlers.UserHandler{DB: db}
	jobHandler := handlers.JobHandler{DB: db}

	// Public auth routes
	r.POST("/auth/signup", authHandler.Signup)
	r.POST("/auth/login", authHandler.Login)
	r.POST("/auth/refresh", authHandler.RefreshToken)

	// Public job browsing
	r.GET("/api/jobs", jobHandler.GetAllJobPosts)
	r.GET("/api/jobs/:id", jobHandler.GetJobPost)

	// Authenticated routes
	api := r.Group("/api")
	api.Use(middleware.Auth(cfg.JWTSecret))
	{
		api.GET("/profile", userHandler.GetProfile)
		api.PATCH("/profile", userHandler.UpdateProfile)

		// Any authenticated user can apply / view their applications
		api.POST("/jobs/:id/apply", jobHandler.ApplyForJob)
		api.GET("/my-applications", jobHandler.GetMyApplications)

		// Employer/admin only
		employer := api.Group("")
		employer.Use(middleware.RequireRole(db, models.RoleEmployer, models.RoleAdmin))
		{
			employer.POST("/jobs", jobHandler.CreateJobPost)
			employer.GET("/my-jobs", jobHandler.GetMyJobPosts)
			employer.GET("/jobs/:id/applications", jobHandler.GetJobApplications)
			employer.PUT("/jobs/applications/:app_id/status", jobHandler.UpdateApplicationStatus)
		}
	}
}
