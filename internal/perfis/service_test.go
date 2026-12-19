package perfis

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/escutas"
	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

type contasFalsas struct {
	contas    []usuarios.Usuario
	favoritos map[uuid.UUID][]usuarios.AlbumFavorito
	// nomesBuscados guarda o nome que chegou à busca, para conferir as minúsculas.
	nomesBuscados []string
}

func (f *contasFalsas) ContaPorNomeUsuario(_ context.Context, nome string) (usuarios.Usuario, bool, error) {
	f.nomesBuscados = append(f.nomesBuscados, nome)
	for _, u := range f.contas {
		if *u.NomeUsuario == nome {
			return u, true, nil
		}
	}
	return usuarios.Usuario{}, false, nil
}

func (f *contasFalsas) FavoritosDe(_ context.Context, usuarioID uuid.UUID) (usuarios.Favoritos, error) {
	albuns := f.favoritos[usuarioID]
	if albuns == nil {
		albuns = []usuarios.AlbumFavorito{}
	}
	return usuarios.Favoritos{Albuns: albuns}, nil
}

// diariosFalsos devolve dados marcados com a marca da conta pedida (na nota e no total), para
// o teste ver de quem são.
type diariosFalsos struct {
	marca map[uuid.UUID]int
}

func (f diariosFalsos) DiarioDe(_ context.Context, usuarioID uuid.UUID, cursorTexto, limiteTexto string) (escutas.PaginaEscutas, error) {
	if cursorTexto == "adulterado" {
		return escutas.PaginaEscutas{}, escutas.ErrCursorInvalido
	}
	return escutas.PaginaEscutas{Itens: []escutas.Escuta{{ID: uuid.New(), Nota: f.marca[usuarioID], OuvidaEm: limiteTexto}}}, nil
}

func (f diariosFalsos) Recentes(_ context.Context, usuarioID uuid.UUID, n int) ([]escutas.Escuta, error) {
	lista := make([]escutas.Escuta, n)
	for i := range lista {
		lista[i] = escutas.Escuta{ID: uuid.New(), Nota: f.marca[usuarioID]}
	}
	return lista, nil
}

func (f diariosFalsos) Estatisticas(_ context.Context, usuarioID uuid.UUID) (escutas.Estatisticas, error) {
	return escutas.Estatisticas{TotalEscutas: f.marca[usuarioID], Distribuicao: make([]int, 10)}, nil
}

func conta(nome string) usuarios.Usuario {
	return usuarios.Usuario{
		ID: uuid.New(), Email: nome + "@x.com", NomeExibicao: "Nome de " + nome, NomeUsuario: &nome, Bio: "bio de " + nome,
	}
}

func cenario() (*Service, *contasFalsas, usuarios.Usuario, usuarios.Usuario) {
	ana, bia := conta("ana.souza"), conta("bia")
	agora := time.Now()
	apagada := conta("apagada")
	apagada.ExclusaoAgendadaEm = &agora
	contas := &contasFalsas{
		contas:    []usuarios.Usuario{ana, bia, apagada},
		favoritos: map[uuid.UUID][]usuarios.AlbumFavorito{bia.ID: {{Titulo: "Clube da Esquina"}}},
	}
	return NewService(contas, diariosFalsos{marca: map[uuid.UUID]int{ana.ID: 1, bia.ID: 2}}), contas, ana, bia
}

func TestPerfilDeOutraPessoa(t *testing.T) {
	s, _, ana, _ := cenario()
	p, err := s.Perfil(context.Background(), ator.Ator{UsuarioID: ana.ID}, "bia")
	if err != nil {
		t.Fatal(err)
	}
	if p.NomeUsuario != "bia" || p.NomeExibicao != "Nome de bia" || p.Bio != "bio de bia" || p.EhVoce {
		t.Errorf("cabeçalho: %+v", p)
	}
	if len(p.Favoritos) != 1 || p.Favoritos[0].Titulo != "Clube da Esquina" {
		t.Errorf("favoritos: %+v", p.Favoritos)
	}
	if p.Estatisticas.TotalEscutas != 2 {
		t.Errorf("estatísticas de outra conta: %+v", p.Estatisticas)
	}
	if len(p.EscutasRecentes) != 8 || slices.ContainsFunc(p.EscutasRecentes, func(e escutas.Escuta) bool { return e.Nota != 2 }) {
		t.Errorf("escutas recentes: %d, de outra conta?", len(p.EscutasRecentes))
	}
}

func TestPerfilNuncaLevaEmailNemID(t *testing.T) {
	s, _, ana, bia := cenario()
	p, err := s.Perfil(context.Background(), ator.Ator{UsuarioID: ana.ID}, "bia")
	if err != nil {
		t.Fatal(err)
	}
	corpo, _ := json.Marshal(p)
	// Em nenhum nível: nem nas escutas, nem no top 4.
	for _, proibido := range []string{bia.Email, bia.ID.String(), ana.ID.String(), "email", "exclusao", "usuarioId"} {
		if strings.Contains(string(corpo), proibido) {
			t.Errorf("a resposta leva %q: %s", proibido, corpo)
		}
	}
	var campos map[string]any
	if err := json.Unmarshal(corpo, &campos); err != nil {
		t.Fatal(err)
	}
	var chaves []string
	for k := range campos {
		chaves = append(chaves, k)
	}
	slices.Sort(chaves)
	want := []string{"bio", "ehVoce", "escutasRecentes", "estatisticas", "favoritos", "nomeExibicao", "nomeUsuario"}
	if !reflect.DeepEqual(chaves, want) {
		t.Errorf("campos %v, esperava só %v", chaves, want)
	}
}

func TestPerfilProprioEMaiusculas(t *testing.T) {
	s, contas, ana, _ := cenario()
	p, err := s.Perfil(context.Background(), ator.Ator{UsuarioID: ana.ID}, "Ana.Souza")
	if err != nil || !p.EhVoce || p.NomeUsuario != "ana.souza" {
		t.Fatalf("perfil = %+v, erro = %v", p, err)
	}
	if p.Favoritos == nil || len(p.Favoritos) != 0 {
		t.Errorf("top 4 vazio deveria vir lista vazia, veio %#v", p.Favoritos)
	}
	if contas.nomesBuscados[0] != "ana.souza" {
		t.Errorf("buscou %q", contas.nomesBuscados[0])
	}
}

func TestPerfilNaoEncontrado(t *testing.T) {
	s, _, ana, _ := cenario()
	a := ator.Ator{UsuarioID: ana.ID}
	for _, nome := range []string{"ninguem", "apagada", ""} {
		if _, err := s.Perfil(context.Background(), a, nome); !errors.Is(err, errPerfilNaoEncontrado) {
			t.Errorf("perfil %q: erro = %v", nome, err)
		}
		if _, err := s.Diario(context.Background(), a, nome, "", ""); !errors.Is(err, errPerfilNaoEncontrado) {
			t.Errorf("diário %q: erro = %v", nome, err)
		}
	}
}

func TestDiarioDeOutraPessoa(t *testing.T) {
	s, _, ana, _ := cenario()
	a := ator.Ator{UsuarioID: ana.ID}
	p, err := s.Diario(context.Background(), a, "BIA", "", "5")
	if err != nil || len(p.Itens) != 1 || p.Itens[0].Nota != 2 || p.Itens[0].OuvidaEm != "5" {
		t.Fatalf("diário = %+v, erro = %v", p, err)
	}
	if _, err := s.Diario(context.Background(), a, "bia", "adulterado", ""); !errors.Is(err, escutas.ErrCursorInvalido) {
		t.Fatalf("cursor adulterado: erro = %v", err)
	}
}
