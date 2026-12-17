// Package db embute as migrações no binário, para a imagem final não precisar de arquivos extras.
package db

import "embed"

// Migrations tem a pasta migrations/ inteira; o goose só lê os arquivos .sql.
//
//go:embed migrations
var Migrations embed.FS
