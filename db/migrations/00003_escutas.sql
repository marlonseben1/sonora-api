-- +goose Up

-- Cada vez que a pessoa escutou um álbum. O mesmo álbum pode ter várias escutas, cada uma com
-- a nota daquele momento; a nota atual do álbum é a da escuta mais recente.
CREATE TABLE escutas (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    usuario_id    uuid        NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    -- RESTRICT: a cópia de um álbum com escutas nunca some por baixo delas.
    album_id      uuid        NOT NULL REFERENCES albuns (id) ON DELETE RESTRICT,
    ouvida_em     date        NOT NULL,
    -- Meias estrelas: 1 = ½ estrela, 10 = 5 estrelas.
    nota          smallint    NOT NULL CHECK (nota BETWEEN 1 AND 10),
    comentario    text        CHECK (char_length(comentario) <= 500),
    criado_em     timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

-- Diário (com cursor em ouvida_em e id) e escutas recentes do perfil.
CREATE INDEX escutas_diario ON escutas (usuario_id, ouvida_em DESC, id DESC);
-- Minhas escutas de um álbum e a nota atual dele.
CREATE INDEX escutas_album ON escutas (usuario_id, album_id, ouvida_em DESC, id DESC);

-- +goose Down

DROP TABLE escutas;
