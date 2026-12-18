// Package usuarios cuida da conta: quem a pessoa é, como entra e o que escolheu no perfil.
package usuarios

import (
	"errors"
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

// AceiteTermo registra que a pessoa aceitou uma versão de um documento.
type AceiteTermo struct {
	UsuarioID uuid.UUID `gorm:"column:usuario_id"`
	Documento string    `gorm:"column:documento"`
	Versao    string    `gorm:"column:versao"`
	AceitoEm  time.Time `gorm:"column:aceito_em"`
}

// TableName diz ao GORM o nome da tabela.
func (AceiteTermo) TableName() string { return "aceites_termos" }

// Aceite é um documento numa versão, como o site manda e recebe.
type Aceite struct {
	Documento string `json:"documento" enums:"termos,privacidade"`
	Versao    string `json:"versao"`
} //	@name	Aceite

// versoesVigentes é a versão atual de cada documento que a pessoa precisa aceitar. Ao
// publicar um texto novo no site, troque a versão aqui no mesmo dia: quem aceitou só a
// anterior passa a ter o documento em termosPendentes e é bloqueado até aceitar de novo.
var versoesVigentes = []Aceite{
	{Documento: "termos", Versao: "2026-12-15"},
	{Documento: "privacidade", Versao: "2026-12-15"},
}

// intervaloTrocaNomeUsuario é o tempo mínimo entre duas escolhas de nome de usuário,
// contando a do primeiro acesso.
const intervaloTrocaNomeUsuario = 30 * 24 * time.Hour

// Conta é o que a pessoa vê da própria conta.
type Conta struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	NomeExibicao string    `json:"nomeExibicao"`
	NomeUsuario  *string   `json:"nomeUsuario" extensions:"x-nullable"`
	Bio          string    `json:"bio"`
	// NomeUsuarioTrocavelEm é a partir de quando o nome de usuário pode ser trocado de novo.
	NomeUsuarioTrocavelEm  *time.Time `json:"nomeUsuarioTrocavelEm" extensions:"x-nullable"`
	PrimeiroAcessoPendente bool       `json:"primeiroAcessoPendente"`
	TermosPendentes        []Aceite   `json:"termosPendentes"`
	// NomeUsuarioSugerido só vem enquanto o primeiro acesso está pendente, para já preencher
	// o campo na tela. Vazio quando nenhuma sugestão estava livre.
	NomeUsuarioSugerido string `json:"nomeUsuarioSugerido,omitempty"`
} //	@name	Conta

// PrimeiroAcesso é o que a pessoa manda para concluir o primeiro acesso.
type PrimeiroAcesso struct {
	NomeUsuario  string   `json:"nomeUsuario"`
	NomeExibicao string   `json:"nomeExibicao"`
	Aceites      []Aceite `json:"aceites"`
	// DeclaroIdadeMinima é a pessoa declarando ter 18 anos ou mais.
	DeclaroIdadeMinima bool `json:"declaroIdadeMinima"`
} //	@name	PrimeiroAcesso

// AlteracaoConta é o corpo da edição do perfil: só os campos enviados mudam (null conta como
// não enviado). bio vazia limpa a bio.
type AlteracaoConta struct {
	NomeExibicao *string `json:"nomeExibicao"`
	NomeUsuario  *string `json:"nomeUsuario"`
	Bio          *string `json:"bio"`
} //	@name	AlteracaoConta

// mudancaConta são as colunas que a edição do perfil grava; nil quer dizer "não mexe".
type mudancaConta struct {
	nomeExibicao *string
	nomeUsuario  *string
	bio          *string
}

// Disponibilidade diz se um nome de usuário pode ser escolhido e, se não, por quê.
type Disponibilidade struct {
	Disponivel bool `json:"disponivel"`
	// Motivo: emUso, invalido ou reservado. Vazio quando o nome está disponível.
	Motivo string `json:"motivo,omitempty" enums:"emUso,invalido,reservado"`
} //	@name	Disponibilidade

var (
	errUsuarioNaoEncontrado      = errors.New("usuário não encontrado")
	errPrimeiroAcessoJaConcluido = errors.New("primeiro acesso já concluído")
	errNomeUsuarioEmUso          = errors.New("nome de usuário em uso")
	errPrimeiroAcessoPendente    = errors.New("primeiro acesso pendente")
	errTermosPendentes           = errors.New("termos pendentes")
	errTrocaNomeUsuarioCedo      = errors.New("troca de nome de usuário antes do prazo")
)
