package config

import (
	"os"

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
