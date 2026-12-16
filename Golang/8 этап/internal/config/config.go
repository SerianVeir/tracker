package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port          string
	DBPath        string
	SessionSecret string
}

func Load() (Config, error) {
	if err := LoadEnvFile(".env"); err != nil && !os.IsNotExist(err) {
		return Config{}, err
	}

	cfg := Config{
		Port:          strings.TrimSpace(os.Getenv("PORT")),
		DBPath:        strings.TrimSpace(os.Getenv("DB_PATH")),
		SessionSecret: os.Getenv("SESSION_SECRET"),
	}

	if cfg.Port == "" {
		return Config{}, fmt.Errorf("переменная PORT не задана")
	}
	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("переменная PORT должна содержать число от 1 до 65535")
	}
	if cfg.DBPath == "" {
		return Config{}, fmt.Errorf("переменная DB_PATH не задана")
	}
	if len(cfg.SessionSecret) < 32 {
		return Config{}, fmt.Errorf("SESSION_SECRET должен содержать не менее 32 символов")
	}

	return cfg, nil
}

func LoadEnvFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "\"'")
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}
