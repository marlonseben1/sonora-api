package usuarios

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// errIdentidadeJaExiste indica que outra request criou a mesma identidade antes desta.
var errIdentidadeJaExiste = errors.New("identidade já existe")

// Repository lê e grava usuarios e identidades.
type Repository struct {
	db *gorm.DB
}

// NewRepository recebe o pool aberto no boot.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// BuscarPorIdentidade acha a conta pelo provedor e sub. ok é false se não existir.
func (r *Repository) BuscarPorIdentidade(ctx context.Context, provedor, sub string) (u Usuario, idt Identidade, ok bool, err error) {
	err = r.db.WithContext(ctx).Where("provedor = ? AND sub = ?", provedor, sub).Take(&idt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Usuario{}, Identidade{}, false, nil
	}
	if err != nil {
		return Usuario{}, Identidade{}, false, fmt.Errorf("buscar identidade: %w", err)
	}
	if err := r.db.WithContext(ctx).Where("id = ?", idt.UsuarioID).Take(&u).Error; err != nil {
		return Usuario{}, Identidade{}, false, fmt.Errorf("buscar usuário: %w", err)
	}
	return u, idt, true, nil
}

// RegistrarLogin guarda o e-mail atual no provedor e cancela a exclusão agendada, se houver.
func (r *Repository) RegistrarLogin(ctx context.Context, usuarioID, identidadeID uuid.UUID, email string, agora time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Identidade{}).Where("id = ?", identidadeID).Update("email", email).Error; err != nil {
			return fmt.Errorf("atualizar e-mail da identidade: %w", err)
		}
		err := tx.Model(&Usuario{}).
			Where("id = ? AND exclusao_agendada_em IS NOT NULL", usuarioID).
			Updates(map[string]any{"exclusao_agendada_em": nil, "atualizado_em": agora}).Error
		if err != nil {
			return fmt.Errorf("cancelar exclusão: %w", err)
		}
		return nil
	})
}

// Criar grava a conta e a identidade juntas. Devolve errIdentidadeJaExiste se a identidade já
// tiver sido criada por outra request.
func (r *Repository) Criar(ctx context.Context, u Usuario, idt Identidade) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		return tx.Create(&idt).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errIdentidadeJaExiste
	}
	if err != nil {
		return fmt.Errorf("criar conta: %w", err)
	}
	return nil
}
