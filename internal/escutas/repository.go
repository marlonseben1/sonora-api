package escutas

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository lê e grava escutas.
type Repository struct {
	db *gorm.DB
}

// NewRepository recebe o pool aberto no boot.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// selecaoComAlbum lê a escuta com o resumo do álbum; quem usa completa com WHERE e ORDER BY.
const selecaoComAlbum = `
	SELECT e.id, e.ouvida_em, e.nota, e.comentario, e.criado_em, e.atualizado_em,
		a.mbid AS album_mbid, a.titulo AS album_titulo, a.credito AS album_credito, a.ano AS album_ano,
		a.tem_capa AS album_tem_capa, a.capa_versao AS album_capa_versao
	FROM escutas e
	JOIN albuns a ON a.id = e.album_id`

// Criar grava uma escuta nova.
func (r *Repository) Criar(ctx context.Context, e linha) error {
	if err := r.db.WithContext(ctx).Create(&e).Error; err != nil {
		return fmt.Errorf("gravar escuta: %w", err)
	}
	return nil
}

// Buscar acha uma escuta da pessoa. ok é false se ela não existir ou for de outra pessoa.
func (r *Repository) Buscar(ctx context.Context, usuarioID, id uuid.UUID) (e Registro, ok bool, err error) {
	var linhas []Registro
	err = r.db.WithContext(ctx).Raw(selecaoComAlbum+` WHERE e.id = ? AND e.usuario_id = ?`, id, usuarioID).
		Scan(&linhas).Error
	if err != nil {
		return Registro{}, false, fmt.Errorf("buscar escuta: %w", err)
	}
	if len(linhas) == 0 {
		return Registro{}, false, nil
	}
	return linhas[0], true, nil
}

// Atualizar grava só as colunas da mudança numa escuta da pessoa. ok é false se a escuta
// não existir ou for de outra pessoa.
func (r *Repository) Atualizar(ctx context.Context, usuarioID, id uuid.UUID, m mudanca) (ok bool, err error) {
	colunas := map[string]any{"atualizado_em": m.atualizadoEm}
	if m.ouvidaEm != nil {
		colunas["ouvida_em"] = *m.ouvidaEm
	}
	if m.nota != nil {
		colunas["nota"] = *m.nota
	}
	if m.comentarioMuda {
		colunas["comentario"] = m.comentario
	}
	res := r.db.WithContext(ctx).Model(&linha{}).Where("id = ? AND usuario_id = ?", id, usuarioID).Updates(colunas)
	if res.Error != nil {
		return false, fmt.Errorf("atualizar escuta: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

// Excluir apaga uma escuta da pessoa. ok é false se ela não existir ou for de outra pessoa.
func (r *Repository) Excluir(ctx context.Context, usuarioID, id uuid.UUID) (ok bool, err error) {
	res := r.db.WithContext(ctx).Where("id = ? AND usuario_id = ?", id, usuarioID).Delete(&linha{})
	if res.Error != nil {
		return false, fmt.Errorf("excluir escuta: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

// Diario lista as escutas da pessoa da mais recente para a mais antiga, começando depois do
// cursor (ou do início, se ele for nil).
func (r *Repository) Diario(ctx context.Context, usuarioID uuid.UUID, depoisDe *cursor, limite int) ([]Registro, error) {
	q := selecaoComAlbum + ` WHERE e.usuario_id = ?`
	args := []any{usuarioID}
	if depoisDe != nil {
		// Comparação de linha: pega o que vem depois de (data, id) na ordem decrescente,
		// usando o índice do diário.
		q += ` AND (e.ouvida_em, e.id) < (?, ?)`
		args = append(args, depoisDe.ouvidaEm, depoisDe.id)
	}
	q += ` ORDER BY e.ouvida_em DESC, e.id DESC LIMIT ?`
	args = append(args, limite)

	var linhas []Registro
	if err := r.db.WithContext(ctx).Raw(q, args...).Scan(&linhas).Error; err != nil {
		return nil, fmt.Errorf("listar diário: %w", err)
	}
	return linhas, nil
}

// DoAlbum lista as escutas da pessoa para um álbum, da mais recente para a mais antiga.
func (r *Repository) DoAlbum(ctx context.Context, usuarioID, albumMBID uuid.UUID) ([]Registro, error) {
	var linhas []Registro
	err := r.db.WithContext(ctx).Raw(selecaoComAlbum+`
		WHERE e.usuario_id = ? AND a.mbid = ?
		ORDER BY e.ouvida_em DESC, e.id DESC`, usuarioID, albumMBID).Scan(&linhas).Error
	if err != nil {
		return nil, fmt.Errorf("listar escutas do álbum: %w", err)
	}
	return linhas, nil
}

// ContagemPorNota conta as escutas da pessoa por nota; notas sem escuta não aparecem.
func (r *Repository) ContagemPorNota(ctx context.Context, usuarioID uuid.UUID) ([]ContagemNota, error) {
	var contagens []ContagemNota
	err := r.db.WithContext(ctx).Raw(`
		SELECT nota, count(*) AS quantidade FROM escutas
		WHERE usuario_id = ?
		GROUP BY nota`, usuarioID).Scan(&contagens).Error
	if err != nil {
		return nil, fmt.Errorf("contar escutas por nota: %w", err)
	}
	return contagens, nil
}

// Todas lista todas as escutas da pessoa, na ordem do diário.
func (r *Repository) Todas(ctx context.Context, usuarioID uuid.UUID) ([]Registro, error) {
	var linhas []Registro
	err := r.db.WithContext(ctx).Raw(selecaoComAlbum+`
		WHERE e.usuario_id = ?
		ORDER BY e.ouvida_em DESC, e.id DESC`, usuarioID).Scan(&linhas).Error
	if err != nil {
		return nil, fmt.Errorf("listar todas as escutas: %w", err)
	}
	return linhas, nil
}
