package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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

// InicioLogin é o que o handler precisa para mandar a pessoa ao Google. State e Verifier
// ficam guardados no navegador (cookie assinado) até o retorno.
type InicioLogin struct {
	URL      string
	State    string
	Verifier string
}

// IniciarLogin gera o state (contra CSRF no retorno) e o verifier do PKCE (o code só vale
// para quem tem o verifier, então um code interceptado não serve para nada).
func (s *Service) IniciarLogin() InicioLogin {
	state := aleatorio()
	verifier := oauth2.GenerateVerifier()
	return InicioLogin{URL: s.provedor.URLDeLogin(state, verifier), State: state, Verifier: verifier}
}

// Entrada é o resultado de um login.
type Entrada struct {
	Refresh                string
	ExpiraEm               time.Time
	PrimeiroAcessoPendente bool
}

// Entrar troca o code do Google, acha ou cria a conta e abre uma sessão nova.
func (s *Service) Entrar(ctx context.Context, code, verifier, userAgent string) (Entrada, error) {
	g, err := s.provedor.Trocar(ctx, code, verifier)
	if err != nil {
		return Entrada{}, err
	}
	u, err := s.contas.EntrarComGoogle(ctx, g)
	if err != nil {
		return Entrada{}, err
	}

	agora := s.agora().UTC()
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
	refresh, t := novoRefresh(sessao.ID, agora)
	if err := s.repo.CriarSessao(ctx, sessao, t); err != nil {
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
		// Outra request usou este refresh entre a busca e a rotação.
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
