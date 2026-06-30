package main

import (
	"log"

	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/database"
	"github.com/hashemiw/BazarakBackend/internal/routes"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)

	r := gin.Default()

	r.Use(func(c *gin.Context) {
		log.Printf("📨 %s %s", c.Request.Method, c.Request.URL.Path)
		c.Next()
	})

	routes.Register(r, db, cfg)

	log.Printf("🚀 Server running on port %s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
