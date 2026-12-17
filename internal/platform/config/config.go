// Package config lê as variáveis de ambiente e falha cedo se faltar alguma.
package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// Valores aceitos em APP_ENV.
const (
	EnvDev  = "dev"
	EnvProd = "prod"
)

// Config é o que o servidor precisa para subir.
type Config struct {
	Env         string // dev ou prod
	Port        string
	DatabaseURL string // conexão como sonora_app (sem DDL)
}

// Load lê a config do servidor. Fora de produção, carrega antes o arquivo .env, se existir.
func Load() (Config, error) {
	if err := carregarDotenv(); err != nil {
		return Config{}, err
	}

	env, err := exigirEnv("APP_ENV")
	if err != nil {
		return Config{}, err
	}
	if env != EnvDev && env != EnvProd {
		return Config{}, fmt.Errorf("APP_ENV deve ser %q ou %q, mas recebeu %q", EnvDev, EnvProd, env)
	}

	databaseURL, err := exigirEnv("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	return Config{Env: env, Port: port, DatabaseURL: databaseURL}, nil
}

// MigrationsDatabaseURL é a conexão como sonora_owner, usada só pelo subcomando migrate.
// Fica separada de Load para o servidor nunca precisar da senha de quem tem DDL.
func MigrationsDatabaseURL() (string, error) {
	if err := carregarDotenv(); err != nil {
		return "", err
	}
	return exigirEnv("MIGRATIONS_DATABASE_URL")
}

// carregarDotenv lê o .env só quando APP_ENV não diz "prod". Em produção as variáveis
// vêm do container; sem APP_ENV definido, Load falha logo depois.
func carregarDotenv() error {
	if os.Getenv("APP_ENV") == EnvProd {
		return nil
	}
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ler .env: %w", err)
	}
	return nil
}

func exigirEnv(nome string) (string, error) {
	valor := os.Getenv(nome)
	if valor == "" {
		return "", fmt.Errorf("variável de ambiente %s não definida", nome)
	}
	return valor, nil
}
