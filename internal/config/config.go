package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	OIDCIssuer      string
	ClientID        string
	ClientSecret    string
	RedirectURL     string
	RequiredGroup   string
	CAKeyPath       string
	SessionSecret   string
	ListenAddr      string
}

func Load() (*Config, error) {
	c := &Config{
		OIDCIssuer:    mustEnv("OIDC_ISSUER"),
		ClientID:      mustEnv("OIDC_CLIENT_ID"),
		ClientSecret:  mustEnv("OIDC_CLIENT_SECRET"),
		RequiredGroup: mustEnv("REQUIRED_GROUP"),
		CAKeyPath:     getEnv("CA_KEY_PATH", "/secrets/ca/ca_key"),
		SessionSecret: mustEnv("SESSION_SECRET"),
		ListenAddr:    getEnv("LISTEN_ADDR", ":8080"),
	}

	host := getEnv("EXTERNAL_HOST", "ssh-key.example.com")
	c.RedirectURL = fmt.Sprintf("https://%s/callback", host)

	if c.OIDCIssuer == "" {
		return nil, fmt.Errorf("OIDC_ISSUER is required")
	}

	return c, nil
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	return strings.TrimSpace(v)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
