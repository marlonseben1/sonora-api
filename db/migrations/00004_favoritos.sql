-- +goose Up

-- O top 4: até 4 álbuns favoritos em ordem. Salvar substitui a lista inteira (apaga as linhas
-- da pessoa e insere as novas), o que evita trocar posições contra o UNIQUE.
CREATE TABLE favoritos (
    usuario_id uuid     NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    posicao    smallint NOT NULL CHECK (posicao BETWEEN 1 AND 4),
    -- RESTRICT: a cópia de um álbum favorito nunca some por baixo do top 4.
    album_id   uuid     NOT NULL REFERENCES albuns (id) ON DELETE RESTRICT,
    PRIMARY KEY (usuario_id, posicao),
    UNIQUE (usuario_id, album_id)
);

-- +goose Down

DROP TABLE favoritos;
