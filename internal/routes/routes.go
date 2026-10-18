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

	r.Use(middleware.BodyLimit(1024 * 1024))
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.PingContext(c.Request.Context()) != nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})
	learningHandler := handlers.LearningHandler{DB: db}
	r.GET("/api/tracks", learningHandler.Tracks)
	authLimit := middleware.AuthLimit(30, time.Minute)
	authHandler := handlers.AuthHandler{DB: db, Secret: cfg.JWTSecret}
	userHandler := handlers.UserHandler{DB: db}
	jobHandler := handlers.JobHandler{DB: db}

	// Public auth routes
	r.POST("/auth/signup", authLimit, authHandler.Signup)
	r.POST("/auth/login", authLimit, authHandler.Login)
	r.POST("/auth/refresh", authLimit, authHandler.RefreshToken)

	// Public job browsing
	r.GET("/api/jobs", jobHandler.GetAllJobPosts)
	r.GET("/api/jobs/:id", jobHandler.GetJobPost)

	// Authenticated routes
	api := r.Group("/api")
	api.Use(middleware.Auth(cfg.JWTSecret, db))
	{
		api.GET("/tracks/:id", learningHandler.Track)
		api.GET("/lessons/:id", learningHandler.Lesson)
		api.GET("/lessons/:id/quiz", learningHandler.Quiz)
		api.POST("/lessons/:id/attempts", learningHandler.Submit)
		api.GET("/progress", learningHandler.Progress)
		api.GET("/motivation", learningHandler.Motivation)
		api.GET("/attempts", learningHandler.Attempts)
		content := api.Group("/admin")
		content.Use(middleware.RequireRole(db, models.RoleAdmin, models.RoleEditor))
		content.GET("/modules", learningHandler.AdminModules)
		content.POST("/modules", learningHandler.CreateModule)
		content.GET("/lessons", learningHandler.AdminLessons)
		content.GET("/lessons/:id", learningHandler.AdminLesson)
		content.POST("/lessons", learningHandler.SaveLesson)
		content.PUT("/lessons/:id", learningHandler.SaveLesson)
		api.POST("/auth/logout", authHandler.Logout)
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
