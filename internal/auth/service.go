package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/token"
	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

type repositorio interface {
	CriarSessao(ctx context.Context, s Sessao, t TokenRefresh) error
	BuscarToken(ctx context.Context, hash []byte) (TokenRefresh, Sessao, bool, error)
	Rotacionar(ctx context.Context, antigoID uuid.UUID, novo TokenRefresh, expira time.Time) (bool, error)
	RevogarSessao(ctx context.Context, sessaoID uuid.UUID, motivo string, agora time.Time) error
	RevogarSessoesDoUsuario(ctx context.Context, usuarioID uuid.UUID, motivo string, agora time.Time) error
	ApagarSessoesExpiradasAntesDe(ctx context.Context, limite time.Time) (int64, error)
}

type provedor interface {
	URLDeLogin(state, verifier string) string
	Trocar(ctx context.Context, code, verifier string) (usuarios.ContaGoogle, error)
}

type contas interface {
	EntrarComGoogle(ctx context.Context, g usuarios.ContaGoogle) (usuarios.Usuario, error)
}

// Service tem as regras de login e sessão.
type Service struct {
	repo     repositorio
	provedor provedor
	contas   contas
	tokens   *token.Assinador
	agora    func() time.Time
}

// NewService cria o Service.
func NewService(repo repositorio, p provedor, c contas, tokens *token.Assinador) *Service {
	return &Service{repo: repo, provedor: p, contas: c, tokens: tokens, agora: time.Now}
}

// InicioLogin é o que o handler precisa para mandar a pessoa ao Google. State, Verifier e
// VoltarPara ficam guardados no navegador (cookie assinado) até o retorno.
type InicioLogin struct {
	URL        string
	State      string
	Verifier   string
	VoltarPara string // "" quando o pedido não era um caminho do próprio site
}

// IniciarLogin gera o state (contra CSRF no retorno) e o verifier do PKCE (o code só vale
// para quem tem o verifier, então um code interceptado não serve para nada).
func (s *Service) IniciarLogin(voltarPara string) InicioLogin {
	state := aleatorio()
	verifier := oauth2.GenerateVerifier()
	return InicioLogin{
		URL:        s.provedor.URLDeLogin(state, verifier),
		State:      state,
		Verifier:   verifier,
		VoltarPara: caminhoSeguro(voltarPara),
	}
}

// caminhoSeguro aceita só caminho relativo do site (/diario, /@ana?aba=top4). Qualquer coisa
// que possa levar a outro site (https://…, //outro.site, /\outro.site) vira "", e o login
// volta para a página padrão. Sem isso, a API viraria um redirecionador aberto.
func caminhoSeguro(voltarPara string) string {
	if len(voltarPara) > 512 || !strings.HasPrefix(voltarPara, "/") ||
		strings.HasPrefix(voltarPara, "//") || strings.ContainsAny(voltarPara, "\\\r\n\t") {
		return ""
	}
	u, err := url.Parse(voltarPara)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return ""
	}
	return voltarPara
}

// TentativaLogin é o que chega na volta do Google: o code e o state da URL, e o que o
// cookie do login guardou no início (vazio se o cookie não veio ou não vale).
type TentativaLogin struct {
	Code          string
	StateRecebido string
	StateEsperado string
	Verifier      string
	UserAgent     string
}

// Entrada é o resultado de um login.
type Entrada struct {
	Refresh                string
	ExpiraEm               time.Time
	PrimeiroAcessoPendente bool
}

// Entrar confere o state, troca o code do Google, acha ou cria a conta e abre uma sessão
// nova. State diferente do guardado no início indica que a volta não veio do login que este
// navegador começou (ou que demorou demais): nada é trocado com o Google.
func (s *Service) Entrar(ctx context.Context, t TentativaLogin) (Entrada, error) {
	// Comparação em tempo constante, para o tempo de resposta não dar pistas do state.
	if t.Code == "" || t.StateEsperado == "" ||
		subtle.ConstantTimeCompare([]byte(t.StateRecebido), []byte(t.StateEsperado)) != 1 {
		return Entrada{}, ErrLoginExpirado
	}

	g, err := s.provedor.Trocar(ctx, t.Code, t.Verifier)
	if err != nil {
		return Entrada{}, err
	}
	u, err := s.contas.EntrarComGoogle(ctx, g)
	if err != nil {
		return Entrada{}, err
	}

	agora := s.agora().UTC()
	// O header pode trazer bytes que não são UTF-8 válido, e o Postgres recusaria o texto.
	userAgent := strings.ToValidUTF8(t.UserAgent, "")
	if r := []rune(userAgent); len(r) > tamanhoMaxUserAgent {
		userAgent = string(r[:tamanhoMaxUserAgent])
	}
	sessao := Sessao{
		ID:          uuid.Must(uuid.NewV7()),
		UsuarioID:   u.ID,
		UserAgent:   userAgent,
		CriadoEm:    agora,
		UltimoUsoEm: agora,
		ExpiraEm:    agora.Add(duracaoSessao),
	}
	refresh, primeiro := novoRefresh(sessao.ID, agora)
	if err := s.repo.CriarSessao(ctx, sessao, primeiro); err != nil {
		return Entrada{}, err
	}
	return Entrada{Refresh: refresh, ExpiraEm: sessao.ExpiraEm, PrimeiroAcessoPendente: u.PrimeiroAcessoPendente()}, nil
}

// Renovacao é o resultado de um refresh: um refresh novo (o antigo deixa de valer) e um
// access token.
type Renovacao struct {
	Refresh         string
	RefreshExpiraEm time.Time
	AccessToken     string
	AccessExpiraEm  time.Time
}

// Renovar troca o refresh por um novo e emite um access token. Um refresh já usado
// apresentado de novo indica que ele vazou: a sessão inteira é revogada, inclusive o
// refresh mais novo, que pode estar com quem roubou.
func (s *Service) Renovar(ctx context.Context, refresh string) (Renovacao, error) {
	agora := s.agora().UTC()

	t, sessao, ok, err := s.repo.BuscarToken(ctx, hashRefresh(refresh))
	if err != nil {
		return Renovacao{}, err
	}
	if !ok || sessao.RevogadaEm != nil || !agora.Before(sessao.ExpiraEm) {
		return Renovacao{}, ErrSessaoRevogada
	}
	if t.UsadoEm != nil {
		return Renovacao{}, s.revogarPorReuso(ctx, sessao.ID, agora)
	}

	novo, novoToken := novoRefresh(sessao.ID, agora)
	expira := agora.Add(duracaoSessao)
	rotacionou, err := s.repo.Rotacionar(ctx, t.ID, novoToken, expira)
	if err != nil {
		return Renovacao{}, err
	}
	if !rotacionou {
		// Entre a busca e a rotação, outra request usou este refresh ou a sessão foi
		// revogada. Revogar de novo uma sessão já revogada não muda nada.
		return Renovacao{}, s.revogarPorReuso(ctx, sessao.ID, agora)
	}

	access, accessExpira, err := s.tokens.Emitir(ator.Ator{UsuarioID: sessao.UsuarioID, SessaoID: sessao.ID}, agora)
	if err != nil {
		return Renovacao{}, err
	}
	return Renovacao{Refresh: novo, RefreshExpiraEm: expira, AccessToken: access, AccessExpiraEm: accessExpira}, nil
}

func (s *Service) revogarPorReuso(ctx context.Context, sessaoID uuid.UUID, agora time.Time) error {
	if err := s.repo.RevogarSessao(ctx, sessaoID, motivoReusoDetectado, agora); err != nil {
		return err
	}
	return ErrSessaoRevogada
}

// Sair revoga a sessão do refresh. Refresh desconhecido não é erro: a pessoa já está fora.
func (s *Service) Sair(ctx context.Context, refresh string) error {
	_, sessao, ok, err := s.repo.BuscarToken(ctx, hashRefresh(refresh))
	if err != nil || !ok {
		return err
	}
	return s.repo.RevogarSessao(ctx, sessao.ID, motivoLogout, s.agora().UTC())
}

// SairDeTodos revoga todas as sessões de quem chamou, inclusive a atual.
func (s *Service) SairDeTodos(ctx context.Context, a ator.Ator) error {
	return s.repo.RevogarSessoesDoUsuario(ctx, a.UsuarioID, motivoSairDeTodos, s.agora().UTC())
}

// ApagarSessoesExpiradas apaga as sessões (e os refresh delas) que expiraram há mais de 30
// dias. Roda na rotina de limpeza, sem ninguém chamando.
func (s *Service) ApagarSessoesExpiradas(ctx context.Context) (int64, error) {
	return s.repo.ApagarSessoesExpiradasAntesDe(ctx, s.agora().UTC().Add(-guardaSessaoExpirada))
}

// novoRefresh gera um refresh opaco. O texto vai para o cookie; o banco guarda só o hash.
func novoRefresh(sessaoID uuid.UUID, agora time.Time) (string, TokenRefresh) {
	refresh := aleatorio()
	return refresh, TokenRefresh{
		ID:       uuid.Must(uuid.NewV7()),
		SessaoID: sessaoID,
		Hash:     hashRefresh(refresh),
		CriadoEm: agora,
	}
}

func hashRefresh(refresh string) []byte {
	h := sha256.Sum256([]byte(refresh))
	return h[:]
}

// aleatorio devolve 32 bytes aleatórios em base64 próprio para URL e cookie.
func aleatorio() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // nunca falha: sem entropia, o Go encerra o processo em vez de devolver erro
	return base64.RawURLEncoding.EncodeToString(b)
}
