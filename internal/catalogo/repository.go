package catalogo

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository lê e grava a cópia local do catálogo.
type Repository struct {
	db *gorm.DB
}

// NewRepository recebe o pool aberto no boot.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// BuscarPorMBID acha a cópia do álbum e os artistas do crédito, na ordem do crédito. ok é
// false se o álbum ainda não foi copiado.
func (r *Repository) BuscarPorMBID(ctx context.Context, mbid uuid.UUID) (a Album, artistas []ArtistaCreditado, ok bool, err error) {
	err = r.db.WithContext(ctx).Where("mbid = ?", mbid).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Album{}, nil, false, nil
	}
	if err != nil {
		return Album{}, nil, false, fmt.Errorf("buscar álbum: %w", err)
	}
	err = r.db.WithContext(ctx).Raw(`
		SELECT ar.mbid, aa.nome_creditado AS nome
		FROM albuns_artistas aa
		JOIN artistas ar ON ar.id = aa.artista_id
		WHERE aa.album_id = ?
		ORDER BY aa.posicao`, a.ID).Scan(&artistas).Error
	if err != nil {
		return Album{}, nil, false, fmt.Errorf("buscar artistas do álbum: %w", err)
	}
	return a, artistas, true, nil
}

// Salvar grava o álbum pelo mbid (cria ou atualiza a cópia), os artistas do crédito e o
// próprio crédito, tudo numa transação. Devolve o id da cópia.
func (r *Repository) Salvar(ctx context.Context, a Album, creditos []CreditoNovo) (uuid.UUID, error) {
	var album struct{ ID uuid.UUID }
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Raw(`
			INSERT INTO albuns (mbid, titulo, credito, tipo_primario, tipos_secundarios,
				data_lancamento, ano, release_mbid, faixas, sincronizado_em)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (mbid) DO UPDATE SET
				titulo = EXCLUDED.titulo,
				credito = EXCLUDED.credito,
				tipo_primario = EXCLUDED.tipo_primario,
				tipos_secundarios = EXCLUDED.tipos_secundarios,
				data_lancamento = EXCLUDED.data_lancamento,
				ano = EXCLUDED.ano,
				release_mbid = EXCLUDED.release_mbid,
				faixas = EXCLUDED.faixas,
				sincronizado_em = EXCLUDED.sincronizado_em
			RETURNING id`,
			a.MBID, a.Titulo, a.Credito, a.TipoPrimario, a.TiposSecundarios,
			a.DataLancamento, a.Ano, a.ReleaseMBID, a.Faixas, a.SincronizadoEm,
		).Scan(&album).Error
		if err != nil {
			return fmt.Errorf("gravar álbum: %w", err)
		}

		if err := tx.Exec("DELETE FROM albuns_artistas WHERE album_id = ?", album.ID).Error; err != nil {
			return fmt.Errorf("limpar crédito do álbum: %w", err)
		}
		// Artistas gravados em ordem de mbid: duas transações com os mesmos artistas travam as
		// linhas na mesma ordem e não ficam esperando uma pela outra.
		porMBID := slices.SortedFunc(slices.Values(creditos), func(a, b CreditoNovo) int {
			return strings.Compare(a.ArtistaMBID.String(), b.ArtistaMBID.String())
		})
		artistaID := map[uuid.UUID]uuid.UUID{}
		for _, c := range porMBID {
			if _, ok := artistaID[c.ArtistaMBID]; ok {
				continue
			}
			var artista struct{ ID uuid.UUID }
			err := tx.Raw(`
				INSERT INTO artistas (mbid, nome, nome_ordenacao)
				VALUES (?, ?, ?)
				ON CONFLICT (mbid) DO UPDATE SET
					nome = EXCLUDED.nome,
					nome_ordenacao = EXCLUDED.nome_ordenacao,
					atualizado_em = now()
				RETURNING id`,
				c.ArtistaMBID, c.Nome, c.NomeOrdenacao,
			).Scan(&artista).Error
			if err != nil {
				return fmt.Errorf("gravar artista: %w", err)
			}
			artistaID[c.ArtistaMBID] = artista.ID
		}

		for i, c := range creditos {
			err := tx.Exec(`
				INSERT INTO albuns_artistas (album_id, posicao, artista_id, nome_creditado, juncao)
				VALUES (?, ?, ?, ?, ?)`,
				album.ID, i, artistaID[c.ArtistaMBID], c.NomeCreditado, c.Juncao,
			).Error
			if err != nil {
				return fmt.Errorf("gravar crédito do álbum: %w", err)
			}
		}
		return nil
	})
	return album.ID, err
}

// TrocarMBID passa a cópia para o mbid novo, depois que o MusicBrainz mesclou o álbum em
// outro. Se outra request já criou a cópia com o mbid novo, não faz nada: as duas linhas
// ficam, e juntar as escutas de uma na outra é trabalho para depois.
func (r *Repository) TrocarMBID(ctx context.Context, antigo, novo uuid.UUID) error {
	err := r.db.WithContext(ctx).Exec("UPDATE albuns SET mbid = ? WHERE mbid = ?", novo, antigo).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("trocar mbid do álbum: %w", err)
	}
	return nil
}
