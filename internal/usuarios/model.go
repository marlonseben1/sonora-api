// Package usuarios cuida da conta: quem a pessoa é, como entra e o que escolheu no perfil.
package usuarios

import (
	"time"

	"github.com/google/uuid"
)

// Usuario é a conta de uma pessoa.
type Usuario struct {
	ID           uuid.UUID `gorm:"column:id"`
	Email        string    `gorm:"column:email"`
	NomeExibicao string    `gorm:"column:nome_exibicao"`
	// NomeUsuario fica nil até a pessoa concluir o primeiro acesso.
	NomeUsuario           *string    `gorm:"column:nome_usuario"`
	NomeUsuarioDefinidoEm *time.Time `gorm:"column:nome_usuario_definido_em"`
	Bio                   string     `gorm:"column:bio"`
	ExclusaoAgendadaEm    *time.Time `gorm:"column:exclusao_agendada_em"`
	CriadoEm              time.Time  `gorm:"column:criado_em"`
	AtualizadoEm          time.Time  `gorm:"column:atualizado_em"`
}

// TableName diz ao GORM o nome da tabela.
func (Usuario) TableName() string { return "usuarios" }

// PrimeiroAcessoPendente diz se a pessoa ainda não escolheu o nome de usuário.
func (u Usuario) PrimeiroAcessoPendente() bool { return u.NomeUsuario == nil }

// Identidade liga a conta a um login externo.
type Identidade struct {
	ID        uuid.UUID `gorm:"column:id"`
	UsuarioID uuid.UUID `gorm:"column:usuario_id"`
	Provedor  string    `gorm:"column:provedor"`
	// Sub é o ID estável da pessoa no provedor. O e-mail pode mudar; o sub não.
	Sub      string    `gorm:"column:sub"`
	Email    string    `gorm:"column:email"`
	CriadoEm time.Time `gorm:"column:criado_em"`
}

// TableName diz ao GORM o nome da tabela.
func (Identidade) TableName() string { return "identidades" }

const provedorGoogle = "google"

// ContaGoogle é o que o login com Google sabe da pessoa, já com o ID token validado.
type ContaGoogle struct {
	Sub   string
	Email string
	Nome  string // pode vir vazio
}
