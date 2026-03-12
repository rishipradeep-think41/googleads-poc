package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	GoogleAdsDevToken  string
	GoogleAdsCustomerID string
	Port               string
}

func Load() (*Config, error) {
	// Load .env if present — silently ignored if the file doesn't exist
	// (e.g. in production where env vars are injected directly)
	_ = godotenv.Load()

	cfg := &Config{
		GoogleClientID:      getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:  getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURL:   getEnv("GOOGLE_REDIRECT_URL", "http://localhost:8080/auth/google/callback"),
		GoogleAdsDevToken:   getEnv("GOOGLE_ADS_DEVELOPER_TOKEN", ""),
		GoogleAdsCustomerID: getEnv("GOOGLE_ADS_CUSTOMER_ID", ""),
		Port:                getEnv("PORT", "8080"),
	}

	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		return cfg, fmt.Errorf("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are required")
	}
	// GOOGLE_ADS_CUSTOMER_ID is optional — it is auto-detected from the connected
	// Google account after OAuth and stored in the database.

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
