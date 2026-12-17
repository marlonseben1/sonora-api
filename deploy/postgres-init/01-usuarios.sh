#!/bin/sh
# Roda uma vez, quando o volume do Postgres é criado. Cria o banco "sonora" e dois usuários:
#   sonora_owner: dono do schema, o único que cria e altera tabelas (usado só por "api migrate")
#   sonora_app:   usado pela API rodando; só lê e grava dados, nunca muda a estrutura
# Assim, mesmo uma falha na API não consegue apagar ou alterar tabelas.
# As permissões do sonora_app nas tabelas vêm numa migração.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" \
  -v owner_password="$SONORA_OWNER_PASSWORD" \
  -v app_password="$SONORA_APP_PASSWORD" <<'SQL'
CREATE ROLE sonora_owner LOGIN PASSWORD :'owner_password';
CREATE ROLE sonora_app LOGIN PASSWORD :'app_password';
CREATE DATABASE sonora OWNER sonora_owner;
REVOKE ALL ON DATABASE sonora FROM PUBLIC;
GRANT CONNECT ON DATABASE sonora TO sonora_app;
SQL
