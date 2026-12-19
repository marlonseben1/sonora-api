// Package usuarios cuida da conta: quem a pessoa é, como entra e o que escolheu no perfil.
package usuarios

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/escutas"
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
	NomeExibicao *string `json:"nomeExibicao" validate:"optional" extensions:"x-nullable"`
	NomeUsuario  *string `json:"nomeUsuario" validate:"optional" extensions:"x-nullable"`
	Bio          *string `json:"bio" validate:"optional" extensions:"x-nullable"`
} //	@name	AlteracaoConta

// mudancaConta são as colunas que a edição do perfil grava; nil quer dizer "não mexe".
type mudancaConta struct {
	nomeExibicao *string
	nomeUsuario  *string
	bio          *string
}

// maxFavoritos é o tamanho do top 4.
const maxFavoritos = 4

// NovosFavoritos é o corpo do PUT do top 4: os MBIDs dos álbuns (até 4), na ordem do top.
type NovosFavoritos struct {
	Albuns []uuid.UUID `json:"albuns" swaggertype:"array,string" format:"uuid"`
} //	@name	NovosFavoritos

// Favoritos é o top 4 em ordem: o primeiro da lista é o 1º lugar. Não tem buracos, então
// lista com menos de 4 quer dizer que as últimas posições estão vazias.
type Favoritos struct {
	Albuns []AlbumFavorito `json:"albuns"`
} //	@name	Favoritos

// AlbumFavorito é o resumo de um álbum do top 4.
type AlbumFavorito struct {
	MBID    uuid.UUID `json:"mbid"`
	Titulo  string    `json:"titulo"`
	Credito string    `json:"credito"`
	Ano     *int      `json:"ano" extensions:"x-nullable"`
	CapaURL *string   `json:"capaUrl" extensions:"x-nullable"`
} //	@name	AlbumFavorito

// favorito é a tabela favoritos.
type favorito struct {
	UsuarioID uuid.UUID `gorm:"column:usuario_id"`
	Posicao   int       `gorm:"column:posicao"`
	AlbumID   uuid.UUID `gorm:"column:album_id"`
}

// TableName diz ao GORM o nome da tabela.
func (favorito) TableName() string { return "favoritos" }

// AlbumDoTop é um álbum do top 4 como o repositório lê do banco, já na ordem das posições.
type AlbumDoTop struct {
	MBID       uuid.UUID  `gorm:"column:mbid"`
	Titulo     string     `gorm:"column:titulo"`
	Credito    string     `gorm:"column:credito"`
	Ano        *int       `gorm:"column:ano"`
	TemCapa    *bool      `gorm:"column:tem_capa"`
	CapaVersao *time.Time `gorm:"column:capa_versao"`
}

// carenciaExclusao é quanto tempo a conta espera entre o pedido de exclusão e ser apagada de
// verdade. Entrar de novo nesse tempo cancela a exclusão.
const carenciaExclusao = 7 * 24 * time.Hour

// ExclusaoConta é o corpo do pedido de exclusão da conta.
type ExclusaoConta struct {
	// Confirmacao é o nome de usuário digitado de novo pela pessoa.
	Confirmacao string `json:"confirmacao"`
} //	@name	ExclusaoConta

// Exportacao é tudo o que a Sonora guarda da pessoa: a conta, como ela entra (o login com o
// Google e os aparelhos), os aceites dos termos, o top 4 e todas as escutas. Só os segredos de
// sessão (o hash dos refresh) ficam de fora.
type Exportacao struct {
	ExportadoEm time.Time             `json:"exportadoEm"`
	Conta       ContaExportada        `json:"conta"`
	Identidades []IdentidadeExportada `json:"identidades"`
	Sessoes     []SessaoExportada     `json:"sessoes"`
	Aceites     []AceiteExportado     `json:"aceites"`
	Favoritos   []AlbumFavorito       `json:"favoritos"`
	Escutas     []escutas.Escuta      `json:"escutas"`
} //	@name	Exportacao

// IdentidadeExportada é um login externo ligado à conta.
type IdentidadeExportada struct {
	Provedor string `json:"provedor" enums:"google"`
	// Sub é o identificador da pessoa no provedor.
	Sub      string    `json:"sub"`
	Email    string    `json:"email"`
	CriadoEm time.Time `json:"criadoEm"`
} //	@name	IdentidadeExportada

// SessaoExportada é um aparelho em que a pessoa entrou, como o banco guarda (inclusive as
// revogadas e as expiradas que a limpeza ainda não apagou).
type SessaoExportada struct {
	UserAgent       string     `json:"userAgent" gorm:"column:user_agent"`
	CriadoEm        time.Time  `json:"criadoEm" gorm:"column:criado_em"`
	UltimoUsoEm     time.Time  `json:"ultimoUsoEm" gorm:"column:ultimo_uso_em"`
	ExpiraEm        time.Time  `json:"expiraEm" gorm:"column:expira_em"`
	RevogadaEm      *time.Time `json:"revogadaEm" gorm:"column:revogada_em" extensions:"x-nullable"`
	MotivoRevogacao *string    `json:"motivoRevogacao" gorm:"column:motivo_revogacao" extensions:"x-nullable" enums:"logout,sair_de_todos,reuso_detectado,exclusao"`
} //	@name	SessaoExportada

// ContaExportada é a conta como vai na exportação, com o e-mail.
type ContaExportada struct {
	ID                    uuid.UUID  `json:"id"`
	Email                 string     `json:"email"`
	NomeExibicao          string     `json:"nomeExibicao"`
	NomeUsuario           string     `json:"nomeUsuario"`
	NomeUsuarioDefinidoEm *time.Time `json:"nomeUsuarioDefinidoEm" extensions:"x-nullable"`
	Bio                   string     `json:"bio"`
	CriadoEm              time.Time  `json:"criadoEm"`
} //	@name	ContaExportada

// AceiteExportado é um documento aceito, com a data do aceite.
type AceiteExportado struct {
	Documento string    `json:"documento" enums:"termos,privacidade"`
	Versao    string    `json:"versao"`
	AceitoEm  time.Time `json:"aceitoEm"`
} //	@name	AceiteExportado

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
