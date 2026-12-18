-- +goose Up

-- A API roda como sonora_app: lê e grava dados, mas não cria nem altera tabelas.
-- O ALTER DEFAULT PRIVILEGES vale para toda tabela que o sonora_owner criar daqui para frente,
-- então as próximas migrações não precisam repetir o GRANT.
GRANT USAGE ON SCHEMA public TO sonora_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO sonora_app;

CREATE TABLE usuarios (
    id                       uuid        PRIMARY KEY DEFAULT uuidv7(),
    email                    text        NOT NULL,
    nome_exibicao            text        NOT NULL CHECK (char_length(nome_exibicao) BETWEEN 1 AND 30),
    nome_usuario             text        UNIQUE CHECK (nome_usuario ~ '^[a-z][a-z0-9_.]{2,19}$'),
    nome_usuario_definido_em timestamptz,
    bio                      text        NOT NULL DEFAULT '' CHECK (char_length(bio) <= 160),
    exclusao_agendada_em     timestamptz,
    criado_em                timestamptz NOT NULL DEFAULT now(),
    atualizado_em            timestamptz NOT NULL DEFAULT now()
);

-- Como a pessoa entra. Fica separada de usuarios para outro provedor entrar depois sem mudar
-- a tabela de usuários. A pessoa é identificada pelo sub do provedor, nunca pelo e-mail.
CREATE TABLE identidades (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    usuario_id uuid        NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    provedor   text        NOT NULL CHECK (provedor IN ('google')),
    sub        text        NOT NULL,
    email      text        NOT NULL,
    criado_em  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provedor, sub)
);

-- Um dispositivo logado. O id vai no access token.
CREATE TABLE sessoes (
    id               uuid        PRIMARY KEY DEFAULT uuidv7(),
    usuario_id       uuid        NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    user_agent       text        NOT NULL DEFAULT '' CHECK (char_length(user_agent) <= 200),
    criado_em        timestamptz NOT NULL DEFAULT now(),
    ultimo_uso_em    timestamptz NOT NULL DEFAULT now(),
    expira_em        timestamptz NOT NULL,
    revogada_em      timestamptz,
    motivo_revogacao text        CHECK (motivo_revogacao IN ('logout', 'sair_de_todos', 'reuso_detectado', 'exclusao'))
);

CREATE INDEX sessoes_ativas_por_usuario ON sessoes (usuario_id) WHERE revogada_em IS NULL;

-- Cada refresh emitido, inclusive os já usados: é assim que um refresh antigo apresentado
-- de novo é reconhecido como reuso. Só o SHA-256 do token é gravado.
CREATE TABLE tokens_refresh (
    id        uuid        PRIMARY KEY DEFAULT uuidv7(),
    sessao_id uuid        NOT NULL REFERENCES sessoes (id) ON DELETE CASCADE,
    hash      bytea       NOT NULL UNIQUE,
    criado_em timestamptz NOT NULL DEFAULT now(),
    usado_em  timestamptz
);

-- Cada refresh deixa uma linha, então a tabela cresce rápido. Sem este índice, apagar uma
-- sessão (logout antigo limpo pela rotina, exclusão de conta) varreria a tabela inteira
-- atrás dos tokens dela no ON DELETE CASCADE.
CREATE INDEX tokens_refresh_por_sessao ON tokens_refresh (sessao_id);

CREATE TABLE aceites_termos (
    usuario_id uuid        NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    documento  text        NOT NULL CHECK (documento IN ('termos', 'privacidade')),
    versao     text        NOT NULL,
    aceito_em  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (usuario_id, documento, versao)
);

-- +goose Down

DROP TABLE aceites_termos;
DROP TABLE tokens_refresh;
DROP TABLE sessoes;
DROP TABLE identidades;
DROP TABLE usuarios;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM sonora_app;
REVOKE USAGE ON SCHEMA public FROM sonora_app;
