package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// ServerConfig is the configuration of cmd/server, read from the environment.
type ServerConfig struct {
	DatabaseURL string
	Addr        string
	// PublicURL is the origin links in emails point to, without a trailing slash.
	PublicURL string
	// MailMode is "log" or "smtp".
	MailMode                                             string
	SMTPHost, SMTPPort, SMTPUser, SMTPPassword, SMTPFrom string
	// TrustProxy reads the client address from X-Forwarded-For (a reverse proxy sits in front).
	TrustProxy bool
}

// LoadServer reads the environment; a .env file found upwards fills in what is not set.
func LoadServer() (ServerConfig, error) {
	if path, ok := findUp(".env"); ok {
		if err := godotenv.Load(path); err != nil {
			return ServerConfig{}, fmt.Errorf("load %s: %w", path, err)
		}
	}
	c := ServerConfig{
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		Addr:         getenv("SERVER_ADDR", ":8081"),
		PublicURL:    strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		MailMode:     getenv("MAIL_MODE", "log"),
		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPPort:     getenv("SMTP_PORT", "587"),
		SMTPUser:     os.Getenv("SMTP_USER"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:     os.Getenv("SMTP_FROM"),
		TrustProxy:   os.Getenv("TRUST_PROXY") == "1",
	}
	if c.DatabaseURL == "" {
		return ServerConfig{}, errors.New("DATABASE_URL is required")
	}
	if c.PublicURL == "" {
		return ServerConfig{}, errors.New("PUBLIC_URL is required")
	}
	switch c.MailMode {
	case "log":
	case "smtp":
		if c.SMTPHost == "" || c.SMTPFrom == "" {
			return ServerConfig{}, errors.New("SMTP_HOST and SMTP_FROM are required when MAIL_MODE=smtp")
		}
	default:
		return ServerConfig{}, fmt.Errorf("MAIL_MODE must be log or smtp, got %q", c.MailMode)
	}
	return c, nil
}
