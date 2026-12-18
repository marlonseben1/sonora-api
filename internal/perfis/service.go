package perfis

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/escutas"
	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

// quantidadeRecentes é quantas escutas recentes o perfil traz. O site mostra 6 no celular e 8
// no desktop.
const quantidadeRecentes = 8

type contas interface {
	ContaPorNomeUsuario(ctx context.Context, nome string) (usuarios.Usuario, bool, error)
	FavoritosDe(ctx context.Context, usuarioID uuid.UUID) (usuarios.Favoritos, error)
}

type diarios interface {
	DiarioDe(ctx context.Context, usuarioID uuid.UUID, cursorTexto, limiteTexto string) (escutas.PaginaEscutas, error)
	Recentes(ctx context.Context, usuarioID uuid.UUID, n int) ([]escutas.Escuta, error)
	Estatisticas(ctx context.Context, usuarioID uuid.UUID) (escutas.Estatisticas, error)
}

// Service tem as regras de quem aparece num perfil.
type Service struct {
	contas  contas
	diarios diarios
}

// NewService cria o Service.
func NewService(c contas, d diarios) *Service {
	return &Service{contas: c, diarios: d}
}

// Perfil monta o perfil de uma pessoa. Qualquer pessoa logada pode ver qualquer perfil ativo.
func (s *Service) Perfil(ctx context.Context, a ator.Ator, nomeUsuario string) (Perfil, error) {
	u, err := s.contaVisivel(ctx, nomeUsuario)
	if err != nil {
		return Perfil{}, err
	}
	favoritos, err := s.contas.FavoritosDe(ctx, u.ID)
	if err != nil {
		return Perfil{}, err
	}
	estatisticas, err := s.diarios.Estatisticas(ctx, u.ID)
	if err != nil {
		return Perfil{}, err
	}
	recentes, err := s.diarios.Recentes(ctx, u.ID, quantidadeRecentes)
	if err != nil {
		return Perfil{}, err
	}
	return Perfil{
		NomeExibicao:    u.NomeExibicao,
		NomeUsuario:     *u.NomeUsuario,
		Bio:             u.Bio,
		Favoritos:       favoritos.Albuns,
		Estatisticas:    estatisticas,
		EscutasRecentes: recentes,
		EhVoce:          u.ID == a.UsuarioID,
	}, nil
}

// Diario é o diário de uma pessoa, só leitura, com as mesmas páginas do meu diário.
func (s *Service) Diario(ctx context.Context, _ ator.Ator, nomeUsuario, cursorTexto, limiteTexto string) (escutas.PaginaEscutas, error) {
	u, err := s.contaVisivel(ctx, nomeUsuario)
	if err != nil {
		return escutas.PaginaEscutas{}, err
	}
	return s.diarios.DiarioDe(ctx, u.ID, cursorTexto, limiteTexto)
}

// contaVisivel acha a conta que aparece em /@nomeUsuario. Nome de usuário só tem minúsculas,
// então /@Ana.Souza acha ana.souza. Conta com exclusão agendada some para os outros (e para
// ela mesma: pedir a exclusão derruba as sessões, e o access token que sobra expira logo).
func (s *Service) contaVisivel(ctx context.Context, nomeUsuario string) (usuarios.Usuario, error) {
	u, ok, err := s.contas.ContaPorNomeUsuario(ctx, strings.ToLower(nomeUsuario))
	if err != nil {
		return usuarios.Usuario{}, err
	}
	if !ok || u.ExclusaoAgendadaEm != nil {
		return usuarios.Usuario{}, errPerfilNaoEncontrado
	}
	return u, nil
}
