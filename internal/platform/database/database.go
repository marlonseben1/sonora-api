// Package database abre a conexão com o Postgres. O pool é aberto uma vez no boot e
// injetado em quem precisa; nunca abrir e fechar conexão a cada request.
package database

import (
	"context"
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open abre o pool e confere se o banco responde.
func Open(ctx context.Context, url string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{
		// Erros voltam como retorno e são logados por quem chamou, com o requestId.
		Logger: logger.Discard,
		// Converte violação de UNIQUE em gorm.ErrDuplicatedKey, sem depender do código do Postgres.
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("pegar pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("conectar no banco: %w", err)
	}

	return db, nil
}
