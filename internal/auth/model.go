// Package auth cuida do login com Google e das sessões: refresh rotativo, access token e logout.
package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Sessao é um dispositivo logado.
type Sessao struct {
	ID              uuid.UUID  `gorm:"column:id"`
	UsuarioID       uuid.UUID  `gorm:"column:usuario_id"`
	UserAgent       string     `gorm:"column:user_agent"`
	CriadoEm        time.Time  `gorm:"column:criado_em"`
	UltimoUsoEm     time.Time  `gorm:"column:ultimo_uso_em"`
	ExpiraEm        time.Time  `gorm:"column:expira_em"`
	RevogadaEm      *time.Time `gorm:"column:revogada_em"`
	MotivoRevogacao *string    `gorm:"column:motivo_revogacao"`
}

// TableName diz ao GORM o nome da tabela.
func (Sessao) TableName() string { return "sessoes" }

// TokenRefresh é um refresh emitido para a sessão. Só o hash é gravado.
type TokenRefresh struct {
	ID       uuid.UUID  `gorm:"column:id"`
	SessaoID uuid.UUID  `gorm:"column:sessao_id"`
	Hash     []byte     `gorm:"column:hash"`
	CriadoEm time.Time  `gorm:"column:criado_em"`
	UsadoEm  *time.Time `gorm:"column:usado_em"`
}

// TableName diz ao GORM o nome da tabela.
func (TokenRefresh) TableName() string { return "tokens_refresh" }

// Motivos gravados em sessoes.motivo_revogacao.
const (
	motivoLogout         = "logout"
	motivoSairDeTodos    = "sair_de_todos"
	motivoReusoDetectado = "reuso_detectado"
)

// guardaSessaoExpirada é quanto tempo uma sessão fica no banco depois de expirar antes de ser
// apagada.
const guardaSessaoExpirada = 30 * 24 * time.Hour

const (
	// duracaoSessao é a vida do refresh. Cada refresh empurra o fim da sessão para frente,
	// então quem usa o site pelo menos uma vez a cada 30 dias não precisa entrar de novo.
	duracaoSessao = 30 * 24 * time.Hour
	// tamanhoMaxUserAgent corta o user agent antes de gravar; ele só serve para a pessoa
	// reconhecer o dispositivo.
	tamanhoMaxUserAgent = 200
)

var (
	// ErrSessaoRevogada cobre refresh desconhecido, de sessão revogada ou expirada, ou já usado.
	ErrSessaoRevogada = errors.New("sessão revogada ou expirada")
	// ErrLoginExpirado cobre state ausente, diferente ou expirado e code recusado pelo
	// Google (expirado ou já usado). Nos dois casos, a saída é começar o login de novo.
	ErrLoginExpirado = errors.New("login expirado ou inválido")
	// ErrEmailNaoVerificado indica conta Google com e-mail não verificado.
	ErrEmailNaoVerificado = errors.New("e-mail do Google não verificado")
)
