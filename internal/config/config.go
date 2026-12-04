package config

import "os"

type Config struct {
	Addr          string
	DBPath        string
	SessionSecret string
	SecureCookies bool
}

func Load() Config {
	return Config{
		Addr:          getenv("ADDR", ":8089"),
		DBPath:        getenv("DB_PATH", "data/jdg.db"),
		SessionSecret: getenv("SESSION_SECRET", "dev-jdg-secret-change-me"),
		SecureCookies: getenv("SECURE_COOKIES", "0") == "1",
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
