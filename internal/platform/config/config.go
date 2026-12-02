// Package config reads settings from environment variables.
// For local work, values can also come from a .env file.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the plant time zone works even on machines without zone files

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL     string
	DatabaseURLTest string
	HTTPAddr        string
	PlantTZName     string
	PlantTZ         *time.Location
	SessionTTL      time.Duration
	CookieSecure    bool
	LogLevel        slog.Level
}

// LoadDotEnv looks for a .env file in the current folder, then in backend/,
// then in each parent folder. Values already set in the environment win.
func LoadDotEnv() {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for {
		for _, p := range []string{filepath.Join(dir, ".env"), filepath.Join(dir, "backend", ".env")} {
			if _, err := os.Stat(p); err == nil {
				_ = godotenv.Load(p)
				return
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

// Load reads the config. It calls LoadDotEnv first.
func Load() (Config, error) {
	LoadDotEnv()
	c := Config{
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		DatabaseURLTest: os.Getenv("DATABASE_URL_TEST"),
		HTTPAddr:        getenv("HTTP_ADDR", ":8081"),
		PlantTZName:     getenv("PLANT_TZ", "Asia/Kolkata"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is not set (copy backend/.env.example to backend/.env)")
	}

	loc, err := time.LoadLocation(c.PlantTZName)
	if err != nil {
		return c, fmt.Errorf("PLANT_TZ %q: %w", c.PlantTZName, err)
	}
	c.PlantTZ = loc

	c.SessionTTL, err = time.ParseDuration(getenv("SESSION_TTL", "12h"))
	if err != nil || c.SessionTTL <= 0 {
		return c, fmt.Errorf("SESSION_TTL must be a duration like 12h")
	}

	c.CookieSecure, err = strconv.ParseBool(getenv("COOKIE_SECURE", "false"))
	if err != nil {
		return c, fmt.Errorf("COOKIE_SECURE must be true or false")
	}

	if err := c.LogLevel.UnmarshalText([]byte(strings.ToUpper(getenv("LOG_LEVEL", "info")))); err != nil {
		return c, fmt.Errorf("LOG_LEVEL must be debug, info, warn or error")
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
