package escutas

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

	"github.com/marlonseben1/sonora-api/internal/catalogo"
	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

type escutaFalsa struct {
	l     linha
	album catalogo.AlbumCopiado
}

type repoFalso struct {
	escutas []*escutaFalsa
	// mudancas guarda o que cada Atualizar recebeu, para conferir que só o que veio no corpo
	// é gravado.
	mudancas []mudanca
}

func (r *repoFalso) comAlbum(e *escutaFalsa) Registro {
	return Registro{
		ID: e.l.ID, OuvidaEm: e.l.OuvidaEm, Nota: e.l.Nota, Comentario: e.l.Comentario,
		CriadoEm: e.l.CriadoEm, AtualizadoEm: e.l.AtualizadoEm,
		AlbumMBID: e.album.MBID, AlbumTitulo: e.album.Titulo, AlbumCredito: e.album.Credito, AlbumAno: e.album.Ano,
	}
}

func (r *repoFalso) achar(usuarioID, id uuid.UUID) *escutaFalsa {
	for _, e := range r.escutas {
		if e.l.ID == id && e.l.UsuarioID == usuarioID {
			return e
		}
	}
	return nil
}

func (r *repoFalso) Criar(_ context.Context, l linha) error {
	for _, a := range []catalogo.AlbumCopiado{clube, abbey} {
		if a.ID == l.AlbumID {
			r.escutas = append(r.escutas, &escutaFalsa{l: l, album: a})
			return nil
		}
	}
	return errors.New("álbum inexistente no repo falso")
}

func (r *repoFalso) Buscar(_ context.Context, usuarioID, id uuid.UUID) (Registro, bool, error) {
	e := r.achar(usuarioID, id)
	if e == nil {
		return Registro{}, false, nil
	}
	return r.comAlbum(e), true, nil
}

func (r *repoFalso) Atualizar(_ context.Context, usuarioID, id uuid.UUID, m mudanca) (bool, error) {
	r.mudancas = append(r.mudancas, m)
	e := r.achar(usuarioID, id)
	if e == nil {
		return false, nil
	}
	if m.ouvidaEm != nil {
		e.l.OuvidaEm = *m.ouvidaEm
	}
	if m.nota != nil {
		e.l.Nota = *m.nota
	}
	if m.comentarioMuda {
		e.l.Comentario = m.comentario
	}
	e.l.AtualizadoEm = m.atualizadoEm
	return true, nil
}

func (r *repoFalso) Excluir(_ context.Context, usuarioID, id uuid.UUID) (bool, error) {
	for i, e := range r.escutas {
		if e.l.ID == id && e.l.UsuarioID == usuarioID {
			r.escutas = slices.Delete(r.escutas, i, i+1)
			return true, nil
		}
	}
	return false, nil
}

// ordenadas devolve as escutas da pessoa na ordem do diário: data e id decrescentes.
func (r *repoFalso) ordenadas(usuarioID uuid.UUID, filtro func(*escutaFalsa) bool) []Registro {
	var lista []Registro
	for _, e := range r.escutas {
		if e.l.UsuarioID == usuarioID && filtro(e) {
			lista = append(lista, r.comAlbum(e))
		}
	}
	slices.SortFunc(lista, func(a, b Registro) int {
		if c := b.OuvidaEm.Compare(a.OuvidaEm); c != 0 {
			return c
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})
	return lista
}

func (r *repoFalso) Diario(_ context.Context, usuarioID uuid.UUID, depoisDe *cursor, limite int) ([]Registro, error) {
	lista := r.ordenadas(usuarioID, func(e *escutaFalsa) bool {
		if depoisDe == nil {
			return true
		}
		if !e.l.OuvidaEm.Equal(depoisDe.ouvidaEm) {
			return e.l.OuvidaEm.Before(depoisDe.ouvidaEm)
		}
		return e.l.ID.String() < depoisDe.id.String()
	})
	return lista[:min(limite, len(lista))], nil
}

func (r *repoFalso) ContagemPorNota(_ context.Context, usuarioID uuid.UUID) ([]ContagemNota, error) {
	porNota := map[int]int{}
	for _, e := range r.escutas {
		if e.l.UsuarioID == usuarioID {
			porNota[e.l.Nota]++
		}
	}
	var contagens []ContagemNota
	for nota, n := range porNota {
		contagens = append(contagens, ContagemNota{Nota: nota, Quantidade: n})
	}
	return contagens, nil
}

func (r *repoFalso) Todas(_ context.Context, usuarioID uuid.UUID) ([]Registro, error) {
	return r.ordenadas(usuarioID, func(*escutaFalsa) bool { return true }), nil
}

func (r *repoFalso) DoAlbum(_ context.Context, usuarioID, albumMBID uuid.UUID) ([]Registro, error) {
	return r.ordenadas(usuarioID, func(e *escutaFalsa) bool { return e.album.MBID == albumMBID }), nil
}

type albunsFalsos struct {
	erro     error
	chamadas int
}

func (f *albunsFalsos) Garantir(_ context.Context, mbid string) (catalogo.AlbumCopiado, error) {
	f.chamadas++
	if f.erro != nil {
		return catalogo.AlbumCopiado{}, f.erro
	}
	for _, a := range []catalogo.AlbumCopiado{clube, abbey} {
		if a.MBID.String() == mbid {
			return a, nil
		}
	}
	return catalogo.AlbumCopiado{}, catalogo.ErrAlbumNaoEncontrado
}

var (
	// 22h no Brasil de 17/12; em UTC+14 já é 18/12 à tarde.
	agoraTeste = time.Date(2026, 12, 18, 1, 0, 0, 0, time.UTC)

	ano1972, ano1969 = 1972, 1969
	clube            = catalogo.AlbumCopiado{ID: uuid.New(), MBID: uuid.New(), Titulo: "Clube da Esquina", Credito: "Milton Nascimento & Lô Borges", Ano: &ano1972} //nolint:gosec // G101 confunde "crédito" do álbum com credencial
	abbey            = catalogo.AlbumCopiado{ID: uuid.New(), MBID: uuid.New(), Titulo: "Abbey Road", Credito: "The Beatles", Ano: &ano1969}

	ana = ator.Ator{UsuarioID: uuid.New(), SessaoID: uuid.New()}
	bia = ator.Ator{UsuarioID: uuid.New(), SessaoID: uuid.New()}
)

func novoServiceTeste() (*Service, *repoFalso, *albunsFalsos) {
	repo, albuns := &repoFalso{}, &albunsFalsos{}
	s := NewService(repo, albuns)
	s.agora = func() time.Time { return agoraTeste }
	return s, repo, albuns
}

func dia(texto string) *data {
	t, err := time.Parse(formatoData, texto)
	if err != nil {
		panic(err)
	}
	return &data{t}
}

func ptr[T any](v T) *T { return &v }

func registrar(t *testing.T, s *Service, a ator.Ator, album catalogo.AlbumCopiado, ouvidaEm string, nota int) Escuta {
	t.Helper()
	e, err := s.Registrar(t.Context(), a, NovaEscuta{AlbumMbid: album.MBID, OuvidaEm: dia(ouvidaEm), Nota: &nota})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func alteracao(t *testing.T, corpo string) AlteracaoEscuta {
	t.Helper()
	var alt AlteracaoEscuta
	if err := json.Unmarshal([]byte(corpo), &alt); err != nil {
		t.Fatal(err)
	}
	return alt
}

func TestRegistrar(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	e, err := s.Registrar(t.Context(), ana, NovaEscuta{
		AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(9), Comentario: ptr("  linda\ndemais  "),
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.OuvidaEm != "2026-12-17" || e.Nota != 9 || e.Comentario == nil || *e.Comentario != "linda\ndemais" {
		t.Fatalf("escuta = %+v", e)
	}
	if e.Album.MBID != clube.MBID || e.Album.Titulo != "Clube da Esquina" || *e.Album.Ano != 1972 || e.Album.CapaURL == nil {
		t.Fatalf("álbum = %+v", e.Album)
	}
	if len(repo.escutas) != 1 || repo.escutas[0].l.UsuarioID != ana.UsuarioID || repo.escutas[0].l.AlbumID != clube.ID {
		t.Fatalf("gravado = %+v", repo.escutas)
	}
}

func TestRegistrarMesmoAlbumDuasVezes(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	registrar(t, s, ana, clube, "2026-01-10", 6)
	registrar(t, s, ana, clube, "2026-12-17", 9)
	if len(repo.escutas) != 2 {
		t.Fatalf("escutas = %d, quer 2", len(repo.escutas))
	}
}

func TestRegistrarValida(t *testing.T) {
	casos := []struct {
		nome   string
		n      NovaEscuta
		campos validacao.Erros
	}{
		{"vazio", NovaEscuta{}, validacao.Erros{"albumMbid": "obrigatorio", "ouvidaEm": "obrigatorio", "nota": "obrigatorio"}},
		{"nota abaixo", NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(0)}, validacao.Erros{"nota": "foraDoIntervalo"}},
		{"nota acima", NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(11)}, validacao.Erros{"nota": "foraDoIntervalo"}},
		{"amanhã até em UTC+14", NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-19"), Nota: ptr(5)}, validacao.Erros{"ouvidaEm": "dataNoFuturo"}},
		{"antes de 1900", NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("1899-12-31"), Nota: ptr(5)}, validacao.Erros{"ouvidaEm": "foraDoIntervalo"}},
		{"comentário longo", NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(5), Comentario: ptr(strings.Repeat("é", 501))}, validacao.Erros{"comentario": "muitoLongo"}},
		{"caractere de controle", NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(5), Comentario: ptr("oi\x00")}, validacao.Erros{"comentario": "caractereInvalido"}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s, repo, albuns := novoServiceTeste()
			_, err := s.Registrar(t.Context(), ana, c.n)
			var campos validacao.Erros
			if !errors.As(err, &campos) || !reflect.DeepEqual(campos, c.campos) {
				t.Fatalf("erro = %v, quer %v", err, c.campos)
			}
			if albuns.chamadas != 0 || len(repo.escutas) != 0 {
				t.Fatal("entrada inválida chegou ao catálogo ou ao banco")
			}
		})
	}
}

func TestRegistrarAceitaHojeNoFusoMaisAdiantado(t *testing.T) {
	s, _, _ := novoServiceTeste()
	// Às 22h de 17/12 no Brasil já é 18/12 em UTC+14.
	registrar(t, s, ana, clube, "2026-12-18", 5)
	registrar(t, s, ana, clube, "1900-01-01", 5)
}

func TestRegistrarComentarioVazioViraNulo(t *testing.T) {
	s, _, _ := novoServiceTeste()
	e, err := s.Registrar(t.Context(), ana, NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(5), Comentario: ptr("  \n ")})
	if err != nil || e.Comentario != nil {
		t.Fatalf("erro = %v, comentário = %v", err, e.Comentario)
	}
}

func TestRegistrarErroDoCatalogo(t *testing.T) {
	for _, erro := range []error{catalogo.ErrAlbumNaoEncontrado, catalogo.ErrCatalogoIndisponivel} {
		s, repo, albuns := novoServiceTeste()
		albuns.erro = erro
		_, err := s.Registrar(t.Context(), ana, NovaEscuta{AlbumMbid: clube.MBID, OuvidaEm: dia("2026-12-17"), Nota: ptr(5)})
		if !errors.Is(err, erro) || len(repo.escutas) != 0 {
			t.Fatalf("erro = %v, quer %v; escutas = %d", err, erro, len(repo.escutas))
		}
	}
}

func TestAlterar(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	e := registrar(t, s, ana, clube, "2026-12-10", 6)
	comComentario, err := s.Alterar(t.Context(), ana, e.ID.String(), alteracao(t, `{"comentario":"mudou"}`))
	if err != nil {
		t.Fatal(err)
	}
	if comComentario.Nota != 6 || comComentario.OuvidaEm != "2026-12-10" || *comComentario.Comentario != "mudou" {
		t.Fatalf("campos ausentes mudaram: %+v", comComentario)
	}
	if m := repo.mudancas[0]; m.nota != nil || m.ouvidaEm != nil || !m.comentarioMuda {
		t.Fatalf("gravou coluna que não veio no corpo: %+v", m)
	}

	alterada, err := s.Alterar(t.Context(), ana, e.ID.String(), alteracao(t, `{"nota":8,"ouvidaEm":"2026-12-11","comentario":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if alterada.Nota != 8 || alterada.OuvidaEm != "2026-12-11" || alterada.Comentario != nil || !alterada.AtualizadoEm.Equal(agoraTeste) {
		t.Fatalf("alterada = %+v", alterada)
	}
	if alterada.Album.MBID != clube.MBID {
		t.Fatalf("álbum = %+v", alterada.Album)
	}
}

func TestAlterarSemCampoNaoGrava(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	e := registrar(t, s, ana, clube, "2026-12-10", 6)
	got, err := s.Alterar(t.Context(), ana, e.ID.String(), alteracao(t, `{}`))
	if err != nil || got.Nota != 6 || len(repo.mudancas) != 0 {
		t.Fatalf("erro = %v, nota = %d, gravações = %d", err, got.Nota, len(repo.mudancas))
	}
	if _, err := s.Alterar(t.Context(), bia, e.ID.String(), alteracao(t, `{}`)); !errors.Is(err, errEscutaNaoEncontrada) {
		t.Fatalf("outra pessoa: erro = %v", err)
	}
}

func TestHorariosEmUTC(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	s.agora = func() time.Time { return time.Date(2026, 12, 17, 22, 0, 0, 123456789, time.FixedZone("BRT", -3*3600)) }
	e := registrar(t, s, ana, clube, "2026-12-17", 6)
	if e.CriadoEm.Location() != time.UTC || e.CriadoEm.Nanosecond() != 123456000 {
		t.Fatalf("criadoEm = %v", e.CriadoEm)
	}
	// Como o pgx devolve timestamptz: no fuso da máquina.
	repo.escutas[0].l.CriadoEm = repo.escutas[0].l.CriadoEm.In(time.FixedZone("BRT", -3*3600))
	p, err := s.Diario(t.Context(), ana, "", "")
	if err != nil || p.Itens[0].CriadoEm.Location() != time.UTC {
		t.Fatalf("erro = %v, criadoEm = %v", err, p.Itens[0].CriadoEm)
	}
}

func TestAlterarValida(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	e := registrar(t, s, ana, clube, "2026-12-10", 6)
	_, err := s.Alterar(t.Context(), ana, e.ID.String(), alteracao(t, `{"nota":null,"ouvidaEm":null,"comentario":"`+strings.Repeat("a", 501)+`"}`))
	var campos validacao.Erros
	want := validacao.Erros{"nota": "obrigatorio", "ouvidaEm": "obrigatorio", "comentario": "muitoLongo"}
	if !errors.As(err, &campos) || !reflect.DeepEqual(campos, want) {
		t.Fatalf("erro = %v, quer %v", err, want)
	}
	if repo.escutas[0].l.Nota != 6 {
		t.Fatal("escuta mudou com entrada inválida")
	}
}

func TestAlterarEExcluirEscutaDeOutraPessoa(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	e := registrar(t, s, ana, clube, "2026-12-10", 6)

	if _, err := s.Alterar(t.Context(), bia, e.ID.String(), alteracao(t, `{"nota":1}`)); !errors.Is(err, errEscutaNaoEncontrada) {
		t.Fatalf("alterar: erro = %v", err)
	}
	if err := s.Excluir(t.Context(), bia, e.ID.String()); !errors.Is(err, errEscutaNaoEncontrada) {
		t.Fatalf("excluir: erro = %v", err)
	}
	if len(repo.escutas) != 1 || repo.escutas[0].l.Nota != 6 {
		t.Fatal("a escuta da outra pessoa mudou")
	}
	for _, id := range []string{"nao-e-uuid", uuid.NewString()} {
		if err := s.Excluir(t.Context(), ana, id); !errors.Is(err, errEscutaNaoEncontrada) {
			t.Fatalf("excluir %q: erro = %v", id, err)
		}
	}
}

func TestExcluir(t *testing.T) {
	s, repo, _ := novoServiceTeste()
	e := registrar(t, s, ana, clube, "2026-12-10", 6)
	if err := s.Excluir(t.Context(), ana, e.ID.String()); err != nil {
		t.Fatal(err)
	}
	if len(repo.escutas) != 0 {
		t.Fatal("não excluiu")
	}
}

func TestDiarioPagina(t *testing.T) {
	s, _, _ := novoServiceTeste()
	// Fora de ordem de propósito: o diário ordena pela data da escuta, não pela de registro.
	for _, d := range []string{"2026-12-03", "2026-12-05", "2026-12-01", "2026-12-04", "2026-12-02"} {
		registrar(t, s, ana, clube, d, 5)
	}
	registrar(t, s, bia, clube, "2026-12-06", 5)

	var datas []string
	cursorTexto := ""
	for pagina := 1; ; pagina++ {
		p, err := s.Diario(t.Context(), ana, cursorTexto, "2")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range p.Itens {
			datas = append(datas, e.OuvidaEm)
		}
		if p.ProximoCursor == nil {
			if pagina != 3 {
				t.Fatalf("acabou na página %d, quer 3", pagina)
			}
			break
		}
		cursorTexto = *p.ProximoCursor
	}
	if want := []string{"2026-12-05", "2026-12-04", "2026-12-03", "2026-12-02", "2026-12-01"}; !reflect.DeepEqual(datas, want) {
		t.Fatalf("datas = %v, quer %v", datas, want)
	}
}

func TestDiarioMesmoDiaNaoRepeteNemPula(t *testing.T) {
	s, _, _ := novoServiceTeste()
	ids := map[uuid.UUID]bool{}
	for range 5 {
		ids[registrar(t, s, ana, clube, "2026-12-10", 5).ID] = true
	}
	vistos := map[uuid.UUID]bool{}
	cursorTexto := ""
	for {
		p, err := s.Diario(t.Context(), ana, cursorTexto, "2")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range p.Itens {
			if vistos[e.ID] {
				t.Fatalf("escuta %v repetida", e.ID)
			}
			vistos[e.ID] = true
		}
		if p.ProximoCursor == nil {
			break
		}
		cursorTexto = *p.ProximoCursor
	}
	if !reflect.DeepEqual(vistos, ids) {
		t.Fatalf("vistas %d de %d", len(vistos), len(ids))
	}
}

func TestDiarioVazioEPadrao(t *testing.T) {
	s, _, _ := novoServiceTeste()
	p, err := s.Diario(t.Context(), ana, "", "")
	if err != nil || p.Itens == nil || len(p.Itens) != 0 || p.ProximoCursor != nil {
		t.Fatalf("erro = %v, página = %+v", err, p)
	}
	for range limitePadrao + 1 {
		registrar(t, s, ana, clube, "2026-12-10", 5)
	}
	p, err = s.Diario(t.Context(), ana, "", "")
	if err != nil || len(p.Itens) != limitePadrao || p.ProximoCursor == nil {
		t.Fatalf("erro = %v, itens = %d", err, len(p.Itens))
	}
}

func TestDiarioEntradaInvalida(t *testing.T) {
	s, _, _ := novoServiceTeste()
	for _, limite := range []string{"0", "51", "dez"} {
		_, err := s.Diario(t.Context(), ana, "", limite)
		var campos validacao.Erros
		if !errors.As(err, &campos) || campos["limite"] != "foraDoIntervalo" {
			t.Fatalf("limite %q: erro = %v", limite, err)
		}
	}
	for _, c := range []string{"%%%", "c2VtLWJhcnJh", cursor{ouvidaEm: agoraTeste, id: uuid.New()}.texto() + "x"} {
		if _, err := s.Diario(t.Context(), ana, c, ""); !errors.Is(err, ErrCursorInvalido) {
			t.Fatalf("cursor %q: erro = %v", c, err)
		}
	}
}

func TestDoAlbum(t *testing.T) {
	s, _, _ := novoServiceTeste()
	r, err := s.DoAlbum(t.Context(), ana, clube.MBID.String())
	if err != nil || r.NotaAtual != nil || r.Escutas == nil || len(r.Escutas) != 0 {
		t.Fatalf("sem escuta: erro = %v, %+v", err, r)
	}

	registrar(t, s, ana, clube, "2026-12-17", 9)
	registrar(t, s, ana, clube, "2026-01-10", 4)
	registrar(t, s, ana, abbey, "2026-12-18", 2)
	registrar(t, s, bia, clube, "2026-12-18", 1)

	r, err = s.DoAlbum(t.Context(), ana, clube.MBID.String())
	if err != nil {
		t.Fatal(err)
	}
	// A nota atual é a da escuta mais recente pela data, mesmo registrada antes da outra.
	if r.NotaAtual == nil || *r.NotaAtual != 9 || len(r.Escutas) != 2 || r.Escutas[0].OuvidaEm != "2026-12-17" {
		t.Fatalf("resultado = %+v", r)
	}

	if _, err := s.DoAlbum(t.Context(), ana, "nao-e-uuid"); !errors.Is(err, catalogo.ErrAlbumNaoEncontrado) {
		t.Fatalf("mbid inválido: erro = %v", err)
	}
}

func TestEstatisticas(t *testing.T) {
	s, _, _ := novoServiceTeste()

	e, err := s.Estatisticas(t.Context(), ana.UsuarioID)
	if err != nil || e.TotalEscutas != 0 || e.Media != nil || !reflect.DeepEqual(e.Distribuicao, make([]int, 10)) {
		t.Fatalf("sem escutas: %+v, erro = %v", e, err)
	}

	// 7 e 8 dão 3,75 estrelas: arredonda para 3,8. As repetidas do mesmo álbum contam.
	registrar(t, s, ana, clube, "2026-01-10", 7)
	registrar(t, s, ana, clube, "2026-02-10", 8)
	registrar(t, s, bia, abbey, "2026-02-10", 1)
	e, err = s.Estatisticas(t.Context(), ana.UsuarioID)
	if err != nil || e.TotalEscutas != 2 || *e.Media != 3.8 {
		t.Fatalf("estatísticas: %+v, erro = %v", e, err)
	}
	if want := []int{0, 0, 0, 0, 0, 0, 1, 1, 0, 0}; !reflect.DeepEqual(e.Distribuicao, want) {
		t.Errorf("distribuição %v, esperava %v", e.Distribuicao, want)
	}

	// 7, 8 e 8: 23/3/2 = 3,833… → 3,8. Com 1 e 10 nas pontas: (23+1+10)/5/2 = 3,4.
	registrar(t, s, ana, abbey, "2026-03-10", 8)
	if e, _ = s.Estatisticas(t.Context(), ana.UsuarioID); *e.Media != 3.8 {
		t.Errorf("média %v, esperava 3.8", *e.Media)
	}
	registrar(t, s, ana, abbey, "2026-04-10", 1)
	registrar(t, s, ana, abbey, "2026-05-10", 10)
	e, _ = s.Estatisticas(t.Context(), ana.UsuarioID)
	if *e.Media != 3.4 || e.Distribuicao[0] != 1 || e.Distribuicao[9] != 1 || e.TotalEscutas != 5 {
		t.Errorf("com as pontas: %+v", e)
	}
}

func TestRecentesEDiarioDe(t *testing.T) {
	s, _, _ := novoServiceTeste()
	for _, d := range []string{"2026-01-01", "2026-03-01", "2026-02-01"} {
		registrar(t, s, ana, clube, d, 6)
	}
	registrar(t, s, bia, abbey, "2026-12-01", 2)

	recentes, err := s.Recentes(t.Context(), ana.UsuarioID, 2)
	if err != nil || len(recentes) != 2 || recentes[0].OuvidaEm != "2026-03-01" || recentes[1].OuvidaEm != "2026-02-01" {
		t.Fatalf("recentes: %+v, erro = %v", recentes, err)
	}
	if recentes, _ = s.Recentes(t.Context(), uuid.New(), 8); recentes == nil || len(recentes) != 0 {
		t.Errorf("sem escutas deveria vir lista vazia, veio %#v", recentes)
	}

	p, err := s.DiarioDe(t.Context(), bia.UsuarioID, "", "")
	if err != nil || len(p.Itens) != 1 || p.Itens[0].Album.Titulo != "Abbey Road" {
		t.Fatalf("diário da bia: %+v, erro = %v", p, err)
	}
}

func TestTodasDe(t *testing.T) {
	s, _, _ := novoServiceTeste()
	for i := range 25 {
		registrar(t, s, ana, clube, time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(formatoData), 6)
	}
	registrar(t, s, bia, abbey, "2026-12-01", 2)

	todas, err := s.TodasDe(t.Context(), ana.UsuarioID)
	if err != nil || len(todas) != 25 || todas[0].OuvidaEm != "2026-01-25" || todas[24].OuvidaEm != "2026-01-01" {
		t.Fatalf("todas: %d, erro = %v", len(todas), err)
	}
	if todas, _ = s.TodasDe(t.Context(), uuid.New()); todas == nil || len(todas) != 0 {
		t.Errorf("sem escutas deveria vir lista vazia, veio %#v", todas)
	}
}
