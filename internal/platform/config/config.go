// Package config lê as variáveis de ambiente e falha cedo se faltar alguma.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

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

	// APIURL e SiteURL são origens sem barra no final (https://api.sonora.app).
	APIURL  string
	SiteURL string

	GoogleClientID     string
	GoogleClientSecret string

	JWTSecret    string // assina o access token
	CookieSecret string // assina o cookie curto do login com Google

	// MusicBrainzContato vai no User-Agent das chamadas ao MusicBrainz (e-mail ou URL), para
	// eles saberem a quem avisar se a Sonora sair das regras de uso.
	MusicBrainzContato string

	// CapasDir é a pasta onde ficam as capas guardadas dos álbuns (um volume do container em
	// produção, fora do backup, porque dá para baixar de novo).
	CapasDir string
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

	cfg := Config{Env: env, Port: port, DatabaseURL: databaseURL}
	if cfg.APIURL, err = exigirOrigem("API_URL"); err != nil {
		return Config{}, err
	}
	if cfg.SiteURL, err = exigirOrigem("SITE_URL"); err != nil {
		return Config{}, err
	}
	if cfg.GoogleClientID, err = exigirEnv("GOOGLE_CLIENT_ID"); err != nil {
		return Config{}, err
	}
	if cfg.GoogleClientSecret, err = exigirEnv("GOOGLE_CLIENT_SECRET"); err != nil {
		return Config{}, err
	}
	if cfg.JWTSecret, err = exigirSegredo("JWT_SECRET"); err != nil {
		return Config{}, err
	}
	if cfg.CookieSecret, err = exigirSegredo("COOKIE_SECRET"); err != nil {
		return Config{}, err
	}
	if cfg.MusicBrainzContato, err = exigirEnv("MUSICBRAINZ_CONTATO"); err != nil {
		return Config{}, err
	}
	if cfg.CapasDir, err = exigirEnv("CAPAS_DIR"); err != nil {
		return Config{}, err
	}
	return cfg, nil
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

// exigirOrigem lê uma URL no formato esquema://host[:porta], sem caminho. A origem do site é
// comparada byte a byte com o header Origin, então uma barra sobrando quebraria o CORS.
func exigirOrigem(nome string) (string, error) {
	valor, err := exigirEnv(nome)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(valor)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("%s deve ser só esquema e host, como https://sonora.app, mas recebeu %q", nome, valor)
	}
	return valor, nil
}

// exigirSegredo lê uma chave de assinatura. Abaixo de 32 bytes, a chave fica fraca para HMAC-SHA256.
func exigirSegredo(nome string) (string, error) {
	valor, err := exigirEnv(nome)
	if err != nil {
		return "", err
	}
	if len(strings.TrimSpace(valor)) < 32 {
		return "", fmt.Errorf("%s deve ter pelo menos 32 caracteres (gere com: openssl rand -base64 32)", nome)
	}
	return valor, nil
}
