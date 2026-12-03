package config

import (
	"os"
	"strconv"
)

type Config struct {
	Addr          string
	DBPath        string
	SessionSecret string
	SecureCookies bool
}

func Load() Config {
	return Config{
		Addr:          getenv("ADDR", ":8088"),
		DBPath:        getenv("DB_PATH", "data/radarowiec.db"),
		SessionSecret: getenv("SESSION_SECRET", "dev-radarowiec-secret-change-me"),
		SecureCookies: getenv("SECURE_COOKIES", "0") == "1",
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func EnvInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
