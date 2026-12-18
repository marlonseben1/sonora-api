package usuarios

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

// tamanhoMaxNomeExibicao é o limite do nome de exibição, em caracteres (não bytes).
const tamanhoMaxNomeExibicao = 30

type repositorio interface {
	BuscarPorIdentidade(ctx context.Context, provedor, sub string) (Usuario, Identidade, bool, error)
	RegistrarLogin(ctx context.Context, usuarioID, identidadeID uuid.UUID, email string, agora time.Time) error
	Criar(ctx context.Context, u Usuario, idt Identidade) error
	BuscarPorID(ctx context.Context, id uuid.UUID) (Usuario, bool, error)
	Aceites(ctx context.Context, usuarioID uuid.UUID) ([]AceiteTermo, error)
	NomeUsuarioEmUso(ctx context.Context, nome string) (bool, error)
	ConcluirPrimeiroAcesso(ctx context.Context, usuarioID uuid.UUID, nomeUsuario, nomeExibicao string, aceites []AceiteTermo, agora time.Time) error
	RegistrarAceites(ctx context.Context, aceites []AceiteTermo) error
}

// Service tem as regras da conta.
type Service struct {
	repo  repositorio
	agora func() time.Time
}

// NewService cria o Service.
func NewService(repo repositorio) *Service {
	return &Service{repo: repo, agora: time.Now}
}

// EntrarComGoogle acha a conta da pessoa ou cria uma nova. Entrar numa conta com exclusão
// agendada cancela a exclusão.
func (s *Service) EntrarComGoogle(ctx context.Context, g ContaGoogle) (Usuario, error) {
	agora := s.agora().UTC()

	u, idt, ok, err := s.repo.BuscarPorIdentidade(ctx, provedorGoogle, g.Sub)
	if err != nil {
		return Usuario{}, err
	}
	if ok {
		return s.registrarLogin(ctx, u, idt, g.Email, agora)
	}

	u = Usuario{
		ID:    uuid.Must(uuid.NewV7()),
		Email: g.Email,
		// Até o primeiro acesso, o nome do Google faz as vezes de nome de exibição e já
		// preenche o campo na tela do primeiro acesso.
		NomeExibicao: nomeExibicaoInicial(g.Nome, g.Email),
		CriadoEm:     agora,
		AtualizadoEm: agora,
	}
	idt = Identidade{
		ID:        uuid.Must(uuid.NewV7()),
		UsuarioID: u.ID,
		Provedor:  provedorGoogle,
		Sub:       g.Sub,
		Email:     g.Email,
		CriadoEm:  agora,
	}
	err = s.repo.Criar(ctx, u, idt)
	if errors.Is(err, errIdentidadeJaExiste) {
		// Duas requests do primeiro login ao mesmo tempo (ex.: duas abas): a outra criou a
		// conta antes. Segue com a que já existe.
		u, idt, ok, err = s.repo.BuscarPorIdentidade(ctx, provedorGoogle, g.Sub)
		if err != nil {
			return Usuario{}, err
		}
		if !ok {
			return Usuario{}, fmt.Errorf("conta sumiu logo depois de criada: %w", errIdentidadeJaExiste)
		}
		return s.registrarLogin(ctx, u, idt, g.Email, agora)
	}
	if err != nil {
		return Usuario{}, err
	}
	return u, nil
}

func (s *Service) registrarLogin(ctx context.Context, u Usuario, idt Identidade, email string, agora time.Time) (Usuario, error) {
	if err := s.repo.RegistrarLogin(ctx, u.ID, idt.ID, email, agora); err != nil {
		return Usuario{}, err
	}
	u.Email = email
	u.ExclusaoAgendadaEm = nil
	return u, nil
}

// MinhaConta devolve a conta de quem chamou. Enquanto o primeiro acesso está pendente,
// traz também uma sugestão de nome de usuário que está livre agora.
func (s *Service) MinhaConta(ctx context.Context, a ator.Ator) (Conta, error) {
	u, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return Conta{}, err
	}
	if !ok {
		return Conta{}, errUsuarioNaoEncontrado
	}
	aceites, err := s.repo.Aceites(ctx, u.ID)
	if err != nil {
		return Conta{}, err
	}

	c := Conta{
		ID:                     u.ID,
		Email:                  u.Email,
		NomeExibicao:           u.NomeExibicao,
		NomeUsuario:            u.NomeUsuario,
		Bio:                    u.Bio,
		PrimeiroAcessoPendente: u.PrimeiroAcessoPendente(),
		TermosPendentes:        termosPendentes(aceites),
	}
	if u.NomeUsuarioDefinidoEm != nil {
		trocavel := u.NomeUsuarioDefinidoEm.Add(intervaloTrocaNomeUsuario).UTC()
		c.NomeUsuarioTrocavelEm = &trocavel
	}
	if c.PrimeiroAcessoPendente {
		if c.NomeUsuarioSugerido, err = s.sugerirNomeUsuario(ctx, u); err != nil {
			return Conta{}, err
		}
	}
	return c, nil
}

// sugerirNomeUsuario devolve o primeiro candidato livre, ou "" se nenhum estava. A sugestão
// não reserva o nome: alguém pode pegá-lo antes, e aí o primeiro acesso responde emUso.
func (s *Service) sugerirNomeUsuario(ctx context.Context, u Usuario) (string, error) {
	nomeGoogle := u.NomeExibicao // até o primeiro acesso, é o nome que veio do Google
	for _, candidato := range candidatosNomeUsuario(nomeGoogle, u.Email) {
		if problemaNomeUsuario(candidato) != "" {
			continue
		}
		emUso, err := s.repo.NomeUsuarioEmUso(ctx, candidato)
		if err != nil {
			return "", err
		}
		if !emUso {
			return candidato, nil
		}
	}
	return "", nil
}

// NomeUsuarioDisponivel responde à checagem que o site faz enquanto a pessoa digita.
func (s *Service) NomeUsuarioDisponivel(ctx context.Context, a ator.Ator, valor string) (Disponibilidade, error) {
	_, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return Disponibilidade{}, err
	}
	if !ok {
		return Disponibilidade{}, errUsuarioNaoEncontrado
	}
	if motivo := problemaNomeUsuario(valor); motivo != "" {
		return Disponibilidade{Motivo: motivo}, nil
	}
	emUso, err := s.repo.NomeUsuarioEmUso(ctx, valor)
	if err != nil {
		return Disponibilidade{}, err
	}
	if emUso {
		return Disponibilidade{Motivo: "emUso"}, nil
	}
	return Disponibilidade{Disponivel: true}, nil
}

// ConcluirPrimeiroAcesso grava o nome de usuário, o nome de exibição e o aceite dos
// documentos vigentes. Só funciona uma vez por conta.
func (s *Service) ConcluirPrimeiroAcesso(ctx context.Context, a ator.Ator, p PrimeiroAcesso) (Conta, error) {
	p.NomeExibicao = strings.TrimSpace(p.NomeExibicao)

	campos := validacao.Erros{}
	switch problema := problemaNomeUsuario(p.NomeUsuario); {
	case p.NomeUsuario == "":
		campos["nomeUsuario"] = "obrigatorio"
	case problema == "invalido":
		campos["nomeUsuario"] = "nomeUsuarioInvalido"
	case problema == "reservado":
		campos["nomeUsuario"] = "reservado"
	}
	switch n := len([]rune(p.NomeExibicao)); {
	case n == 0:
		campos["nomeExibicao"] = "obrigatorio"
	case n > tamanhoMaxNomeExibicao:
		campos["nomeExibicao"] = "muitoLongo"
	case strings.ContainsFunc(p.NomeExibicao, unicode.IsControl):
		// Quebra de linha, tab e afins não cabem num nome de uma linha só, e o caractere
		// nulo nem é aceito pelo Postgres.
		campos["nomeExibicao"] = "caractereInvalido"
	}
	if !aceitaTodosVigentes(p.Aceites) {
		campos["aceites"] = "obrigatorio"
	}
	if !p.DeclaroIdadeMinima {
		campos["declaroIdadeMinima"] = "obrigatorio"
	}
	if len(campos) > 0 {
		return Conta{}, campos
	}

	agora := s.agora().UTC()
	err := s.repo.ConcluirPrimeiroAcesso(ctx, a.UsuarioID, p.NomeUsuario, p.NomeExibicao, aceitesVigentes(a, agora), agora)
	if err != nil {
		return Conta{}, err
	}
	return s.MinhaConta(ctx, a)
}

// AceitarTermos registra o aceite das versões vigentes que a pessoa mandou. Versão que não
// é a vigente é recusada: aceitar um texto que não está mais publicado não vale nada.
func (s *Service) AceitarTermos(ctx context.Context, a ator.Ator, aceites []Aceite) error {
	if len(aceites) == 0 {
		return validacao.Erros{"aceites": "obrigatorio"}
	}
	agora := s.agora().UTC()
	registros := make([]AceiteTermo, 0, len(aceites))
	for _, ac := range aceites {
		if !slices.Contains(versoesVigentes, ac) {
			return validacao.Erros{"aceites": "obrigatorio"}
		}
		registros = append(registros, AceiteTermo{UsuarioID: a.UsuarioID, Documento: ac.Documento, Versao: ac.Versao, AceitoEm: agora})
	}
	return s.repo.RegistrarAceites(ctx, registros)
}

// ConferirCadastro diz se a pessoa já pode usar o resto do site: devolve
// errPrimeiroAcessoPendente enquanto ela não escolheu o nome de usuário e errTermosPendentes
// enquanto não aceitou a versão vigente de algum documento.
func (s *Service) ConferirCadastro(ctx context.Context, a ator.Ator) error {
	u, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return err
	}
	if !ok {
		return errUsuarioNaoEncontrado
	}
	if u.PrimeiroAcessoPendente() {
		return errPrimeiroAcessoPendente
	}
	aceites, err := s.repo.Aceites(ctx, u.ID)
	if err != nil {
		return err
	}
	if len(termosPendentes(aceites)) > 0 {
		return errTermosPendentes
	}
	return nil
}

// termosPendentes lista os documentos cuja versão vigente a pessoa ainda não aceitou.
func termosPendentes(aceites []AceiteTermo) []Aceite {
	pendentes := []Aceite{}
	for _, v := range versoesVigentes {
		aceito := slices.ContainsFunc(aceites, func(ac AceiteTermo) bool {
			return ac.Documento == v.Documento && ac.Versao == v.Versao
		})
		if !aceito {
			pendentes = append(pendentes, v)
		}
	}
	return pendentes
}

// aceitaTodosVigentes diz se a lista cobre a versão vigente de todos os documentos.
func aceitaTodosVigentes(aceites []Aceite) bool {
	for _, v := range versoesVigentes {
		if !slices.Contains(aceites, v) {
			return false
		}
	}
	return true
}

func aceitesVigentes(a ator.Ator, agora time.Time) []AceiteTermo {
	registros := make([]AceiteTermo, 0, len(versoesVigentes))
	for _, v := range versoesVigentes {
		registros = append(registros, AceiteTermo{UsuarioID: a.UsuarioID, Documento: v.Documento, Versao: v.Versao, AceitoEm: agora})
	}
	return registros
}

// nomeExibicaoInicial usa o nome do Google cortado no limite. Sem nome, usa o que vem antes
// do @ do e-mail.
func nomeExibicaoInicial(nome, email string) string {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		nome, _, _ = strings.Cut(email, "@")
	}
	if r := []rune(nome); len(r) > tamanhoMaxNomeExibicao {
		nome = strings.TrimSpace(string(r[:tamanhoMaxNomeExibicao]))
	}
	return nome
}
