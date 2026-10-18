package main

import (
	"log"
	"net/http"
	"time"

	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/database"
	"github.com/hashemiw/BazarakBackend/internal/routes"
	"github.com/hashemiw/BazarakBackend/internal/webui"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	db := database.Connect(cfg)

	r := gin.Default()
	// Do not trust client-supplied proxy headers by default.
	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}

	r.Use(func(c *gin.Context) {
		log.Printf("📨 %s %s", c.Request.Method, c.Request.URL.Path)
		c.Next()
	})

	routes.Register(r, db, cfg)
	webui.Register(r)

	log.Printf("🚀 Server running on port %s", cfg.Port)
	server := &http.Server{Addr: ":" + cfg.Port, Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
