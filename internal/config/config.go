package config

import (
	"fmt"
	"os"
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

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
