package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DBUrl       string
	JWTSecret   string
	Port        string
	FrontendURL string
}

func Load() *Config {
	// Load .env file if present (ignored if it doesn't exist)
	_ = godotenv.Load()

	return &Config{
		DBUrl:       os.Getenv("DB_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		Port:        getEnv("PORT", "8080"),
		FrontendURL: getEnv("FRONTEND_URL", "http://localhost:5173"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (c *Config) Validate() error {
	if c.DBUrl == "" {
		return fmt.Errorf("DB_URL is required")
	}
	if len(c.JWTSecret) < 32 || strings.Contains(c.JWTSecret, "change-this") {
		return fmt.Errorf("JWT_SECRET must be a unique secret of at least 32 bytes")
	}
	if c.FrontendURL == "" || c.FrontendURL == "*" {
		return fmt.Errorf("FRONTEND_URL must be an explicit origin")
	}
	return nil
}
