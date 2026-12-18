-- +goose Up

-- Cópia local do catálogo do MusicBrainz, feita sob demanda: um álbum só entra aqui quando
-- alguém abre o detalhe dele. A busca nunca grava nada.

CREATE TABLE artistas (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    mbid           uuid        NOT NULL UNIQUE,
    nome           text        NOT NULL,
    nome_ordenacao text        NOT NULL,
    criado_em      timestamptz NOT NULL DEFAULT now(),
    atualizado_em  timestamptz NOT NULL DEFAULT now()
);

-- Um álbum é um "release group" do MusicBrainz: a obra, acima das edições (original,
-- remaster, deluxe). O id fica só dentro do banco; para fora, o álbum é o mbid.
CREATE TABLE albuns (
    id                uuid        PRIMARY KEY DEFAULT uuidv7(),
    mbid              uuid        NOT NULL UNIQUE,
    titulo            text        NOT NULL,
    credito           text        NOT NULL,
    tipo_primario     text        CHECK (tipo_primario IN ('Album', 'EP')),
    tipos_secundarios text[]      NOT NULL DEFAULT '{}',
    data_lancamento   text,
    ano               smallint,
    -- Edição de onde vieram as faixas.
    release_mbid      uuid,
    faixas            jsonb       NOT NULL DEFAULT '[]',
    tem_capa          boolean,
    capa_id           text,
    capa_versao       timestamptz,
    sincronizado_em   timestamptz NOT NULL,
    criado_em         timestamptz NOT NULL DEFAULT now()
);

-- O crédito do álbum, artista por artista e na ordem em que aparece.
CREATE TABLE albuns_artistas (
    album_id       uuid     NOT NULL REFERENCES albuns (id) ON DELETE CASCADE,
    posicao        smallint NOT NULL,
    artista_id     uuid     NOT NULL REFERENCES artistas (id),
    nome_creditado text     NOT NULL,
    juncao         text     NOT NULL DEFAULT '',
    PRIMARY KEY (album_id, posicao)
);

-- +goose Down

DROP TABLE albuns_artistas;
DROP TABLE albuns;
DROP TABLE artistas;
