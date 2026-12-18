package usuarios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// tamanhoMaxNomeExibicao é o limite do nome de exibição, em caracteres (não bytes).
const tamanhoMaxNomeExibicao = 30

type repositorio interface {
	BuscarPorIdentidade(ctx context.Context, provedor, sub string) (Usuario, Identidade, bool, error)
	RegistrarLogin(ctx context.Context, usuarioID, identidadeID uuid.UUID, email string, agora time.Time) error
	Criar(ctx context.Context, u Usuario, idt Identidade) error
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
	u.ExclusaoAgendadaEm = nil
	return u, nil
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
