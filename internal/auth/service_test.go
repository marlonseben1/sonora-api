package auth

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/token"
	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

// repoFalso guarda sessões e tokens em memória, com a mesma regra do Rotacionar real:
// um token já usado não rotaciona de novo.
type repoFalso struct {
	sessoes map[uuid.UUID]*Sessao
	tokens  []*TokenRefresh
	// antesDeRotacionar roda no início do Rotacionar, para simular outra request mexendo no
	// banco entre a busca e a rotação.
	antesDeRotacionar func()
}

func novoRepoFalso() *repoFalso {
	return &repoFalso{sessoes: map[uuid.UUID]*Sessao{}}
}

func (r *repoFalso) CriarSessao(_ context.Context, s Sessao, t TokenRefresh) error {
	r.sessoes[s.ID] = &s
	r.tokens = append(r.tokens, &t)
	return nil
}

func (r *repoFalso) BuscarToken(_ context.Context, hash []byte) (TokenRefresh, Sessao, bool, error) {
	for _, t := range r.tokens {
		if bytes.Equal(t.Hash, hash) {
			return *t, *r.sessoes[t.SessaoID], true, nil
		}
	}
	return TokenRefresh{}, Sessao{}, false, nil
}

func (r *repoFalso) Rotacionar(_ context.Context, antigoID uuid.UUID, novo TokenRefresh, expira time.Time) (bool, error) {
	if r.antesDeRotacionar != nil {
		r.antesDeRotacionar()
	}
	s := r.sessoes[novo.SessaoID]
	if s.RevogadaEm != nil {
		return false, nil
	}
	for _, t := range r.tokens {
		if t.ID == antigoID {
			if t.UsadoEm != nil {
				return false, nil
			}
			t.UsadoEm = &novo.CriadoEm
		}
	}
	r.tokens = append(r.tokens, &novo)
	s.UltimoUsoEm, s.ExpiraEm = novo.CriadoEm, expira
	return true, nil
}

func (r *repoFalso) RevogarSessao(_ context.Context, sessaoID uuid.UUID, motivo string, agora time.Time) error {
	if s := r.sessoes[sessaoID]; s.RevogadaEm == nil {
		s.RevogadaEm, s.MotivoRevogacao = &agora, &motivo
	}
	return nil
}

func (r *repoFalso) RevogarSessoesDoUsuario(_ context.Context, usuarioID uuid.UUID, motivo string, agora time.Time) error {
	for _, s := range r.sessoes {
		if s.UsuarioID == usuarioID && s.RevogadaEm == nil {
			s.RevogadaEm, s.MotivoRevogacao = &agora, &motivo
		}
	}
	return nil
}

func (r *repoFalso) ApagarSessoesExpiradasAntesDe(_ context.Context, limite time.Time) (int64, error) {
	var n int64
	for id, s := range r.sessoes {
		if s.ExpiraEm.Before(limite) {
			delete(r.sessoes, id)
			n++
		}
	}
	return n, nil
}

type provedorFalso struct {
	conta  usuarios.ContaGoogle
	err    error
	trocas int
}

func (p *provedorFalso) URLDeLogin(state, _ string) string {
	return "https://google.test/?state=" + state
}

func (p *provedorFalso) Trocar(context.Context, string, string) (usuarios.ContaGoogle, error) {
	p.trocas++
	return p.conta, p.err
}

type contasFalsas struct {
	usuario usuarios.Usuario
}

func (c contasFalsas) EntrarComGoogle(context.Context, usuarios.ContaGoogle) (usuarios.Usuario, error) {
	return c.usuario, nil
}

var chaveTeste = []byte("chave-de-teste-com-mais-de-32-bytes!!")

type cenario struct {
	svc      *Service
	repo     *repoFalso
	provedor *provedorFalso
	agora    time.Time
}

func novoCenario(t *testing.T, u usuarios.Usuario, provedorErr error) *cenario {
	t.Helper()
	// Relógio real: o Validar do access token confere a validade contra o horário de agora.
	c := &cenario{
		repo:     novoRepoFalso(),
		provedor: &provedorFalso{conta: usuarios.ContaGoogle{Sub: "123"}, err: provedorErr},
		agora:    time.Now().UTC().Truncate(time.Second),
	}
	c.svc = NewService(c.repo, c.provedor, contasFalsas{usuario: u}, token.New(chaveTeste))
	c.svc.agora = func() time.Time { return c.agora }
	return c
}

func usuarioCom(nomeUsuario *string) usuarios.Usuario {
	return usuarios.Usuario{ID: uuid.Must(uuid.NewV7()), NomeUsuario: nomeUsuario}
}

// tentativaValida é uma volta do Google com o mesmo state que o início guardou.
func tentativaValida() TentativaLogin {
	return TentativaLogin{Code: "code", StateRecebido: "state", StateEsperado: "state", Verifier: "verifier", UserAgent: "Mozilla/5.0"}
}

func (c *cenario) entrar(t *testing.T) Entrada {
	t.Helper()
	e, err := c.svc.Entrar(context.Background(), tentativaValida())
	if err != nil {
		t.Fatalf("Entrar: %v", err)
	}
	return e
}

func TestEntrarAbreSessaoGuardandoSoOHash(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)

	e := c.entrar(t)

	if !e.PrimeiroAcessoPendente {
		t.Error("conta sem nome de usuário deveria ter primeiro acesso pendente")
	}
	if len(c.repo.tokens) != 1 {
		t.Fatalf("esperava 1 refresh gravado, veio %d", len(c.repo.tokens))
	}
	if bytes.Equal(c.repo.tokens[0].Hash, []byte(e.Refresh)) {
		t.Error("o refresh foi gravado em texto, e não o hash")
	}
	if want := c.agora.Add(duracaoSessao); !e.ExpiraEm.Equal(want) {
		t.Errorf("sessão expira em %v, esperava %v", e.ExpiraEm, want)
	}
}

func TestEntrarComPrimeiroAcessoConcluido(t *testing.T) {
	nome := "ana"
	c := novoCenario(t, usuarioCom(&nome), nil)

	if c.entrar(t).PrimeiroAcessoPendente {
		t.Error("conta com nome de usuário não deveria ter primeiro acesso pendente")
	}
}

func TestEntrarSemEmailVerificadoNaoAbreSessao(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), ErrEmailNaoVerificado)

	_, err := c.svc.Entrar(context.Background(), tentativaValida())

	if !errors.Is(err, ErrEmailNaoVerificado) {
		t.Fatalf("esperava ErrEmailNaoVerificado, veio %v", err)
	}
	if len(c.repo.sessoes) != 0 {
		t.Error("abriu sessão para e-mail não verificado")
	}
}

func TestRenovarRotacionaEEmiteAccessToken(t *testing.T) {
	u := usuarioCom(nil)
	c := novoCenario(t, u, nil)
	e := c.entrar(t)

	c.agora = c.agora.Add(time.Hour)
	r, err := c.svc.Renovar(context.Background(), e.Refresh)
	if err != nil {
		t.Fatalf("Renovar: %v", err)
	}

	if r.Refresh == e.Refresh {
		t.Error("o refresh não mudou")
	}
	if want := c.agora.Add(duracaoSessao); !r.RefreshExpiraEm.Equal(want) {
		t.Errorf("a sessão não foi estendida: expira em %v, esperava %v", r.RefreshExpiraEm, want)
	}
	a, err := token.New(chaveTeste).Validar(r.AccessToken)
	if err != nil {
		t.Fatalf("access token inválido: %v", err)
	}
	if a.UsuarioID != u.ID {
		t.Errorf("access token é do usuário %v, esperava %v", a.UsuarioID, u.ID)
	}
}

func TestRenovarComRefreshJaUsadoRevogaASessaoInteira(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	e := c.entrar(t)
	r, err := c.svc.Renovar(context.Background(), e.Refresh)
	if err != nil {
		t.Fatalf("Renovar: %v", err)
	}

	_, err = c.svc.Renovar(context.Background(), e.Refresh)
	if !errors.Is(err, ErrSessaoRevogada) {
		t.Fatalf("reuso deveria dar ErrSessaoRevogada, veio %v", err)
	}

	// O refresh mais novo pode estar com quem roubou o antigo: também deixa de valer.
	if _, err := c.svc.Renovar(context.Background(), r.Refresh); !errors.Is(err, ErrSessaoRevogada) {
		t.Fatalf("o refresh novo deveria ter caído junto, veio %v", err)
	}
	for _, s := range c.repo.sessoes {
		if s.MotivoRevogacao == nil || *s.MotivoRevogacao != motivoReusoDetectado {
			t.Errorf("motivo da revogação: %v, esperava %q", s.MotivoRevogacao, motivoReusoDetectado)
		}
	}
}

func TestRenovarRecusaSessaoExpiradaOuDesconhecida(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	e := c.entrar(t)

	if _, err := c.svc.Renovar(context.Background(), "nao-existe"); !errors.Is(err, ErrSessaoRevogada) {
		t.Errorf("refresh desconhecido: esperava ErrSessaoRevogada, veio %v", err)
	}

	c.agora = c.agora.Add(duracaoSessao)
	if _, err := c.svc.Renovar(context.Background(), e.Refresh); !errors.Is(err, ErrSessaoRevogada) {
		t.Errorf("sessão expirada: esperava ErrSessaoRevogada, veio %v", err)
	}
}

func TestSairRevogaSoASessaoAtual(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	celular := c.entrar(t)
	notebook := c.entrar(t)

	if err := c.svc.Sair(context.Background(), celular.Refresh); err != nil {
		t.Fatalf("Sair: %v", err)
	}

	if _, err := c.svc.Renovar(context.Background(), celular.Refresh); !errors.Is(err, ErrSessaoRevogada) {
		t.Errorf("sessão de quem saiu continua valendo: %v", err)
	}
	if _, err := c.svc.Renovar(context.Background(), notebook.Refresh); err != nil {
		t.Errorf("a outra sessão caiu junto: %v", err)
	}
	if err := c.svc.Sair(context.Background(), "nao-existe"); err != nil {
		t.Errorf("sair com refresh desconhecido não deveria dar erro: %v", err)
	}
}

func TestSairDeTodosRevogaSoAsSessoesDeQuemChamou(t *testing.T) {
	ana := usuarioCom(nil)
	c := novoCenario(t, ana, nil)
	e := c.entrar(t)
	outra := Sessao{ID: uuid.Must(uuid.NewV7()), UsuarioID: uuid.Must(uuid.NewV7()), ExpiraEm: c.agora.Add(time.Hour)}
	c.repo.sessoes[outra.ID] = &outra

	if err := c.svc.SairDeTodos(context.Background(), ator.Ator{UsuarioID: ana.ID}); err != nil {
		t.Fatalf("SairDeTodos: %v", err)
	}

	if _, err := c.svc.Renovar(context.Background(), e.Refresh); !errors.Is(err, ErrSessaoRevogada) {
		t.Errorf("sessão da ana continua valendo: %v", err)
	}
	if outra.RevogadaEm != nil {
		t.Error("revogou a sessão de outra pessoa")
	}
}

func TestIniciarLoginSoAceitaVoltarParaDoProprioSite(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	casos := map[string]string{
		"/diario":                      "/diario",
		"/@ana?aba=top4":               "/@ana?aba=top4",
		"":                             "",
		"diario":                       "",
		"https://outro.site":           "",
		"//outro.site":                 "",
		"/\\outro.site":                "",
		"/diario\r\nX: y":              "",
		"javascript:alert(1)":          "",
		"/" + strings.Repeat("a", 512): "",
	}
	for pedido, want := range casos {
		if got := c.svc.IniciarLogin(pedido).VoltarPara; got != want {
			t.Errorf("IniciarLogin(%q).VoltarPara = %q, esperava %q", pedido, got, want)
		}
	}
}

func TestEntrarComStateErradoOuAusenteNaoAbreSessao(t *testing.T) {
	casos := map[string]func(*TentativaLogin){
		"state diferente":          func(l *TentativaLogin) { l.StateRecebido = "outro" },
		"sem state na URL":         func(l *TentativaLogin) { l.StateRecebido = "" },
		"sem cookie do login":      func(l *TentativaLogin) { l.StateEsperado = "" },
		"sem state nos dois lados": func(l *TentativaLogin) { l.StateRecebido, l.StateEsperado = "", "" },
		"sem code":                 func(l *TentativaLogin) { l.Code = "" },
	}
	for nome, estragar := range casos {
		t.Run(nome, func(t *testing.T) {
			c := novoCenario(t, usuarioCom(nil), nil)
			l := tentativaValida()
			estragar(&l)

			_, err := c.svc.Entrar(context.Background(), l)

			if !errors.Is(err, ErrLoginExpirado) {
				t.Fatalf("esperava ErrLoginExpirado, veio %v", err)
			}
			if c.provedor.trocas != 0 {
				t.Error("trocou o code no Google mesmo com o state inválido")
			}
			if len(c.repo.sessoes) != 0 {
				t.Error("abriu sessão com o state inválido")
			}
		})
	}
}

func TestEntrarGravaUserAgentValidoECortado(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	l := tentativaValida()
	l.UserAgent = "Navegador\xff" + strings.Repeat("é", 300)

	if _, err := c.svc.Entrar(context.Background(), l); err != nil {
		t.Fatalf("Entrar: %v", err)
	}

	for _, s := range c.repo.sessoes {
		if !utf8.ValidString(s.UserAgent) {
			t.Errorf("user agent gravado com UTF-8 inválido: %q", s.UserAgent)
		}
		if n := utf8.RuneCountInString(s.UserAgent); n != tamanhoMaxUserAgent {
			t.Errorf("user agent com %d caracteres, esperava %d", n, tamanhoMaxUserAgent)
		}
	}
}

func TestRenovarQuandoOutraRequestRotacionaAntesRevogaASessao(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	e := c.entrar(t)
	// Outra request usa o mesmo refresh entre a busca e a rotação desta.
	c.repo.antesDeRotacionar = func() {
		agora := c.agora
		c.repo.tokens[0].UsadoEm = &agora
	}

	_, err := c.svc.Renovar(context.Background(), e.Refresh)

	if !errors.Is(err, ErrSessaoRevogada) {
		t.Fatalf("esperava ErrSessaoRevogada, veio %v", err)
	}
	for _, s := range c.repo.sessoes {
		if s.MotivoRevogacao == nil || *s.MotivoRevogacao != motivoReusoDetectado {
			t.Errorf("motivo da revogação: %v, esperava %q", s.MotivoRevogacao, motivoReusoDetectado)
		}
	}
}

func TestRenovarNaoRessuscitaSessaoQueSaiuNoMeioDoCaminho(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	e := c.entrar(t)
	// A pessoa clica em sair em outra aba enquanto esta faz o refresh.
	c.repo.antesDeRotacionar = func() {
		for _, s := range c.repo.sessoes {
			_ = c.repo.RevogarSessao(context.Background(), s.ID, motivoLogout, c.agora)
		}
	}

	_, err := c.svc.Renovar(context.Background(), e.Refresh)

	if !errors.Is(err, ErrSessaoRevogada) {
		t.Fatalf("esperava ErrSessaoRevogada, veio %v", err)
	}
	for _, s := range c.repo.sessoes {
		if s.MotivoRevogacao == nil || *s.MotivoRevogacao != motivoLogout {
			t.Errorf("motivo da revogação: %v, esperava continuar %q", s.MotivoRevogacao, motivoLogout)
		}
	}
}

func TestApagarSessoesExpiradasHaMaisDe30Dias(t *testing.T) {
	c := novoCenario(t, usuarioCom(nil), nil)
	antiga, recente, ativa := c.entrar(t), c.entrar(t), c.entrar(t)
	expiraEm := func(e Entrada, quando time.Time) {
		for _, s := range c.repo.sessoes {
			for _, tk := range c.repo.tokens {
				if tk.SessaoID == s.ID && tk.Hash != nil && string(tk.Hash) == string(hashRefresh(e.Refresh)) {
					s.ExpiraEm = quando
				}
			}
		}
	}
	expiraEm(antiga, c.agora.Add(-31*24*time.Hour))
	expiraEm(recente, c.agora.Add(-29*24*time.Hour))

	n, err := c.svc.ApagarSessoesExpiradas(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("apagadas = %d, erro = %v", n, err)
	}
	if len(c.repo.sessoes) != 2 {
		t.Errorf("sobraram %d sessões, esperava a recente e a ativa", len(c.repo.sessoes))
	}
	if _, err := c.svc.Renovar(context.Background(), ativa.Refresh); err != nil {
		t.Errorf("a sessão ativa caiu: %v", err)
	}
}
