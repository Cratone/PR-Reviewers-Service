package config

import (
	"log"
	"os"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	HTTPServer HTTPServer `yaml:"http_server"`
	Postgres   Postgres   `yaml:"postgres"`
	Assignment Assignment `yaml:"assignment"`
}

type HTTPServer struct {
	Address         string        `yaml:"address" env-default:":8080"`
	Timeout         time.Duration `yaml:"timeout" env-default:"5s"`
	IdleTimeout     time.Duration `yaml:"idle_timeout" env-default:"60s"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout" env-default:"10s"`
}

type Postgres struct {
	DSN           string `yaml:"dsn" env-required:"true"`
	MaxConns      int32  `yaml:"max_conns" env-default:"10"`
	RunMigrations bool   `yaml:"run_migrations" env-default:"true"`
}

type Assignment struct {
	ReviewersPerPR int `yaml:"reviewers_per_pr" env-default:"2"`
}

func MustLoad() *Config {
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		log.Fatal("CONFIG_PATH is not set")
	}

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		log.Fatalf("config file does not exist: %s", configPath)
	}

	var cfg Config
	if err := cleanenv.ReadConfig(configPath, &cfg); err != nil {
		log.Fatalf("cannot read config: %s", err)
	}

	return &cfg
}
