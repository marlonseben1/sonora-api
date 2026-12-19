package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository lê e grava sessoes e tokens_refresh.
type Repository struct {
	db *gorm.DB
}

// NewRepository recebe o pool aberto no boot.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// CriarSessao grava a sessão e o primeiro refresh dela.
func (r *Repository) CriarSessao(ctx context.Context, s Sessao, t TokenRefresh) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&s).Error; err != nil {
			return err
		}
		return tx.Create(&t).Error
	})
	if err != nil {
		return fmt.Errorf("criar sessão: %w", err)
	}
	return nil
}

// BuscarToken acha o refresh pelo hash, junto com a sessão dele. ok é false se não existir.
func (r *Repository) BuscarToken(ctx context.Context, hash []byte) (t TokenRefresh, s Sessao, ok bool, err error) {
	err = r.db.WithContext(ctx).Where("hash = ?", hash).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TokenRefresh{}, Sessao{}, false, nil
	}
	if err != nil {
		return TokenRefresh{}, Sessao{}, false, fmt.Errorf("buscar refresh: %w", err)
	}
	if err := r.db.WithContext(ctx).Where("id = ?", t.SessaoID).Take(&s).Error; err != nil {
		return TokenRefresh{}, Sessao{}, false, fmt.Errorf("buscar sessão: %w", err)
	}
	return t, s, true, nil
}

// errNaoRotacionou desfaz a transação do Rotacionar sem ser um erro para quem chamou.
var errNaoRotacionou = errors.New("refresh já usado ou sessão revogada")

// Rotacionar marca o refresh antigo como usado, grava o novo e estende a sessão, tudo junto.
// Devolve false sem mudar nada se, desde a busca, outra request usou o refresh antigo ou a
// sessão foi revogada (por exemplo, a pessoa saiu em outra aba).
func (r *Repository) Rotacionar(ctx context.Context, antigoID uuid.UUID, novo TokenRefresh, expira time.Time) (bool, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// O "usado_em IS NULL" no UPDATE faz do Postgres o juiz: com duas requests ao mesmo
		// tempo, só uma muda a linha.
		res := tx.Model(&TokenRefresh{}).
			Where("id = ? AND usado_em IS NULL", antigoID).
			Update("usado_em", novo.CriadoEm)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errNaoRotacionou
		}
		if err := tx.Create(&novo).Error; err != nil {
			return err
		}
		res = tx.Model(&Sessao{}).Where("id = ? AND revogada_em IS NULL", novo.SessaoID).
			Updates(map[string]any{"ultimo_uso_em": novo.CriadoEm, "expira_em": expira})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errNaoRotacionou
		}
		return nil
	})
	if errors.Is(err, errNaoRotacionou) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("rotacionar refresh: %w", err)
	}
	return true, nil
}

// RevogarSessao revoga uma sessão. Sessão já revogada fica como estava.
func (r *Repository) RevogarSessao(ctx context.Context, sessaoID uuid.UUID, motivo string, agora time.Time) error {
	err := r.db.WithContext(ctx).Model(&Sessao{}).
		Where("id = ? AND revogada_em IS NULL", sessaoID).
		Updates(map[string]any{"revogada_em": agora, "motivo_revogacao": motivo}).Error
	if err != nil {
		return fmt.Errorf("revogar sessão: %w", err)
	}
	return nil
}

// RevogarSessoesDoUsuario revoga todas as sessões ativas da pessoa.
func (r *Repository) RevogarSessoesDoUsuario(ctx context.Context, usuarioID uuid.UUID, motivo string, agora time.Time) error {
	err := r.db.WithContext(ctx).Model(&Sessao{}).
		Where("usuario_id = ? AND revogada_em IS NULL", usuarioID).
		Updates(map[string]any{"revogada_em": agora, "motivo_revogacao": motivo}).Error
	if err != nil {
		return fmt.Errorf("revogar sessões do usuário: %w", err)
	}
	return nil
}

// ApagarSessoesExpiradasAntesDe apaga as sessões que expiraram antes de limite. O ON DELETE
// CASCADE leva os refresh delas.
func (r *Repository) ApagarSessoesExpiradasAntesDe(ctx context.Context, limite time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Where("expira_em < ?", limite).Delete(&Sessao{})
	if res.Error != nil {
		return 0, fmt.Errorf("apagar sessões expiradas: %w", res.Error)
	}
	return res.RowsAffected, nil
}
