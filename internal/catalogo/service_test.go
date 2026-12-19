package catalogo

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/musicbrainz"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

type albumFalso struct {
	album    Album
	creditos []CreditoNovo
}

type repoFalso struct {
	albuns map[uuid.UUID]*albumFalso
	salvos int
	trocas [][2]uuid.UUID
	// antesDaTroca, se não nil, roda no começo do TrocarMBID (para simular outra request).
	antesDaTroca func()
}

func novoRepoFalso() *repoFalso {
	return &repoFalso{albuns: map[uuid.UUID]*albumFalso{}}
}

func (r *repoFalso) BuscarPorMBID(_ context.Context, mbid uuid.UUID) (Album, []ArtistaCreditado, bool, error) {
	a, ok := r.albuns[mbid]
	if !ok {
		return Album{}, nil, false, nil
	}
	var artistas []ArtistaCreditado
	for _, c := range a.creditos {
		artistas = append(artistas, ArtistaCreditado{MBID: c.ArtistaMBID, Nome: c.NomeCreditado})
	}
	return a.album, artistas, true, nil
}

func (r *repoFalso) Salvar(_ context.Context, a Album, creditos []CreditoNovo) (Album, error) {
	r.salvos++
	a.ID = uuid.New()
	if existente, ok := r.albuns[a.MBID]; ok {
		// Como o upsert de verdade: o estado da capa fica como estava.
		e := existente.album
		a.ID, a.TemCapa, a.CapaID, a.CapaVersao = e.ID, e.TemCapa, e.CapaID, e.CapaVersao
	}
	r.albuns[a.MBID] = &albumFalso{album: a, creditos: creditos}
	return a, nil
}

func (r *repoFalso) TrocarMBID(_ context.Context, antigo, novo uuid.UUID) (bool, error) {
	r.trocas = append(r.trocas, [2]uuid.UUID{antigo, novo})
	if r.antesDaTroca != nil {
		r.antesDaTroca()
	}
	if _, ok := r.albuns[novo]; ok {
		return false, nil
	}
	a := r.albuns[antigo]
	delete(r.albuns, antigo)
	a.album.MBID = novo
	a.album.TemCapa, a.album.CapaID, a.album.CapaVersao = nil, nil, nil
	r.albuns[novo] = a
	return true, nil
}

func (r *repoFalso) GuardarCapa(_ context.Context, mbid uuid.UUID, capaID string, versao time.Time) error {
	a := &r.albuns[mbid].album
	tem := true
	a.TemCapa, a.CapaID, a.CapaVersao = &tem, &capaID, &versao
	return nil
}

func (r *repoFalso) MarcarSemCapa(_ context.Context, mbid uuid.UUID) error {
	a := &r.albuns[mbid].album
	tem := false
	a.TemCapa, a.CapaID, a.CapaVersao = &tem, nil, nil
	return nil
}

func (r *repoFalso) AlbunsParaCapa(context.Context) ([]Album, error) {
	var lista []Album
	for _, a := range r.albuns {
		if a.album.TemCapa == nil || a.album.CapaVersao != nil {
			lista = append(lista, a.album)
		}
	}
	return lista, nil
}

type mbFalso struct {
	busca     musicbrainz.ResultadoBusca
	erroBusca error
	buscas    []string // "texto|limite|offset" de cada chamada
	tipos     []string

	releaseGroups map[string]musicbrainz.ReleaseGroup
	releases      map[string][]musicbrainz.Release
	faixas        map[string][]musicbrainz.Faixa
	// erro, quando não nil, é devolvido por todas as chamadas do detalhe.
	erro error
	// erroReleases simula o MusicBrainz caindo depois de responder o release group.
	erroReleases error
	chamadas     int
}

func (m *mbFalso) BuscarReleaseGroups(_ context.Context, texto string, tipos []string, limite, offset int) (musicbrainz.ResultadoBusca, error) {
	m.buscas = append(m.buscas, strings.Join([]string{texto, strconv.Itoa(limite), strconv.Itoa(offset)}, "|"))
	m.tipos = tipos
	return m.busca, m.erroBusca
}

func (m *mbFalso) ReleaseGroup(_ context.Context, mbid string) (musicbrainz.ReleaseGroup, error) {
	m.chamadas++
	if m.erro != nil {
		return musicbrainz.ReleaseGroup{}, m.erro
	}
	rg, ok := m.releaseGroups[mbid]
	if !ok {
		return musicbrainz.ReleaseGroup{}, musicbrainz.ErrNaoEncontrado
	}
	return rg, nil
}

func (m *mbFalso) ReleasesOficiais(_ context.Context, rgMBID string) ([]musicbrainz.Release, error) {
	m.chamadas++
	if m.erroReleases != nil {
		return nil, m.erroReleases
	}
	return m.releases[rgMBID], m.erro
}

func (m *mbFalso) Faixas(_ context.Context, releaseMBID string) ([]musicbrainz.Faixa, error) {
	m.chamadas++
	return m.faixas[releaseMBID], m.erro
}

var (
	agoraTeste = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

	clubeMBID     = uuid.MustParse("3c3a8f4b-3f0e-4a52-9b6c-2f1a6b1d7e01")
	miltonMBID    = uuid.MustParse("a1b2c3d4-0000-4000-8000-000000000001")
	loMBID        = uuid.MustParse("a1b2c3d4-0000-4000-8000-000000000002")
	edicao1972    = uuid.MustParse("b0000000-0000-4000-8000-000000001972")
	edicao1995    = uuid.MustParse("b0000000-0000-4000-8000-000000001995")
	edicaoSemData = uuid.MustParse("b0000000-0000-4000-8000-000000000000")
)

func clubeDaEsquina() musicbrainz.ReleaseGroup {
	return musicbrainz.ReleaseGroup{
		MBID:             clubeMBID.String(),
		Titulo:           "Clube da Esquina",
		TipoPrimario:     "Album",
		TiposSecundarios: []string{},
		DataLancamento:   "1972-03",
		Creditos: []musicbrainz.Credito{
			{ArtistaMBID: miltonMBID.String(), Nome: "Milton Nascimento", NomeOrdenacao: "Nascimento, Milton", NomeCreditado: "Milton Nascimento", Juncao: " & "}, //nolint:gosec // G101 confunde "crédito" do álbum com credencial
			{ArtistaMBID: loMBID.String(), Nome: "Lô Borges", NomeOrdenacao: "Borges, Lô", NomeCreditado: "Lô Borges"},
		},
	}
}

func duracao(ms int) *int { return &ms }

func novoMBFalso() *mbFalso {
	return &mbFalso{
		releaseGroups: map[string]musicbrainz.ReleaseGroup{clubeMBID.String(): clubeDaEsquina()},
		releases: map[string][]musicbrainz.Release{clubeMBID.String(): {
			{MBID: edicaoSemData.String(), Data: ""},
			{MBID: edicao1995.String(), Data: "1995"},
			{MBID: edicao1972.String(), Data: "1972-03"},
		}},
		faixas: map[string][]musicbrainz.Faixa{
			edicao1972.String(): {
				{Disco: 1, Posicao: 1, Titulo: "Tudo que você podia ser", DuracaoMs: duracao(178000)},
				{Disco: 2, Posicao: 1, Titulo: "Ao que vai nascer"},
			},
			edicao1995.String(): {{Disco: 1, Posicao: 1, Titulo: "Remaster"}},
		},
	}
}

func novoServiceTeste(t *testing.T, repo *repoFalso, mb *mbFalso) *Service {
	t.Helper()
	s := NewService(repo, mb, novoCAAFalso(), t.TempDir())
	s.agora = func() time.Time { return agoraTeste }
	return s
}

func copiaDoClube(sincronizadoEm time.Time) *albumFalso {
	return &albumFalso{
		album: Album{ //nolint:gosec // G101 confunde "crédito" do álbum com credencial
			MBID:           clubeMBID,
			Titulo:         "Clube da Esquina (cópia)",
			Credito:        "Milton Nascimento & Lô Borges",
			TipoPrimario:   "Album",
			SincronizadoEm: sincronizadoEm,
		},
		creditos: []CreditoNovo{{ArtistaMBID: miltonMBID, NomeCreditado: "Milton Nascimento"}}, //nolint:gosec // G101 confunde "crédito" do álbum com credencial
	}
}

func TestBuscarValida(t *testing.T) {
	casos := []struct {
		nome, q, pagina string
		campos          validacao.Erros
	}{
		{"q vazio", "   ", "", validacao.Erros{"q": "obrigatorio"}},
		{"q longo demais", strings.Repeat("á", 101), "", validacao.Erros{"q": "muitoLongo"}},
		{"página zero", "clube", "0", validacao.Erros{"pagina": "foraDoIntervalo"}},
		{"página acima do limite", "clube", "51", validacao.Erros{"pagina": "foraDoIntervalo"}},
		{"página não numérica", "clube", "dois", validacao.Erros{"pagina": "foraDoIntervalo"}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			mb := novoMBFalso()
			_, err := novoServiceTeste(t, novoRepoFalso(), mb).Buscar(t.Context(), c.q, c.pagina)
			var campos validacao.Erros
			if !errors.As(err, &campos) || !reflect.DeepEqual(campos, c.campos) {
				t.Fatalf("erro = %v, quer %v", err, c.campos)
			}
			if len(mb.buscas) != 0 {
				t.Fatal("chamou o MusicBrainz com entrada inválida")
			}
		})
	}
}

func TestBuscarMontaPagina(t *testing.T) {
	mb := novoMBFalso()
	single := clubeDaEsquina()
	single.MBID = uuid.NewString()
	single.TipoPrimario = "Single"
	mb.busca = musicbrainz.ResultadoBusca{Total: 45, ReleaseGroups: []musicbrainz.ReleaseGroup{clubeDaEsquina(), single}}

	p, err := novoServiceTeste(t, novoRepoFalso(), mb).Buscar(t.Context(), "  clube   esquina ", "2")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"clube esquina|20|20"}; !reflect.DeepEqual(mb.buscas, want) {
		t.Fatalf("chamadas = %v, quer %v", mb.buscas, want)
	}
	if !reflect.DeepEqual(mb.tipos, []string{"Album", "EP"}) {
		t.Fatalf("tipos = %v", mb.tipos)
	}
	if p.Pagina != 2 || !p.TemMais {
		t.Fatalf("pagina = %d, temMais = %v", p.Pagina, p.TemMais)
	}
	if len(p.Itens) != 1 {
		t.Fatalf("itens = %d, quer 1 (o single fica de fora)", len(p.Itens))
	}
	it := p.Itens[0]
	if it.MBID != clubeMBID || it.Credito != "Milton Nascimento & Lô Borges" || it.Ano == nil || *it.Ano != 1972 {
		t.Fatalf("item = %+v", it)
	}
	if it.CapaURL == nil || *it.CapaURL != "https://coverartarchive.org/release-group/"+clubeMBID.String()+"/front-250" {
		t.Fatalf("capaUrl = %v", it.CapaURL)
	}
}

func TestBuscarUltimaPaginaNaoTemMais(t *testing.T) {
	mb := novoMBFalso()
	mb.busca = musicbrainz.ResultadoBusca{Total: 21, ReleaseGroups: []musicbrainz.ReleaseGroup{clubeDaEsquina()}}
	p, err := novoServiceTeste(t, novoRepoFalso(), mb).Buscar(t.Context(), "clube", "2")
	if err != nil {
		t.Fatal(err)
	}
	if p.TemMais {
		t.Fatal("temMais = true na última página")
	}
}

func TestBuscarUsaCache(t *testing.T) {
	mb := novoMBFalso()
	mb.busca = musicbrainz.ResultadoBusca{Total: 1, ReleaseGroups: []musicbrainz.ReleaseGroup{clubeDaEsquina()}}
	s := novoServiceTeste(t, novoRepoFalso(), mb)

	for _, q := range []string{"Clube", "clube"} {
		if _, err := s.Buscar(t.Context(), q, ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(mb.buscas) != 1 {
		t.Fatalf("chamadas = %d, quer 1 (a segunda vem do cache)", len(mb.buscas))
	}

	s.agora = func() time.Time { return agoraTeste.Add(validadeBusca + time.Second) }
	if _, err := s.Buscar(t.Context(), "clube", ""); err != nil {
		t.Fatal(err)
	}
	if len(mb.buscas) != 2 {
		t.Fatalf("chamadas = %d, quer 2 (o cache expirou)", len(mb.buscas))
	}
}

func TestBuscarCacheTemLimite(t *testing.T) {
	mb := novoMBFalso()
	s := novoServiceTeste(t, novoRepoFalso(), mb)
	for i := range buscasMax + 10 {
		if _, err := s.Buscar(t.Context(), "busca "+strconv.Itoa(i), ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.buscas) > buscasMax {
		t.Fatalf("cache com %d buscas, limite %d", len(s.buscas), buscasMax)
	}
}

func TestBuscarMusicBrainzFora(t *testing.T) {
	mb := novoMBFalso()
	mb.erroBusca = musicbrainz.ErrIndisponivel
	_, err := novoServiceTeste(t, novoRepoFalso(), mb).Buscar(t.Context(), "clube", "")
	if !errors.Is(err, ErrCatalogoIndisponivel) {
		t.Fatalf("erro = %v, quer ErrCatalogoIndisponivel", err)
	}
}

func TestDetalheMBIDInvalido(t *testing.T) {
	mb := novoMBFalso()
	_, err := novoServiceTeste(t, novoRepoFalso(), mb).Detalhe(t.Context(), "nao-e-uuid")
	if !errors.Is(err, ErrAlbumNaoEncontrado) {
		t.Fatalf("erro = %v", err)
	}
	if mb.chamadas != 0 {
		t.Fatal("chamou o MusicBrainz com mbid inválido")
	}
}

func TestDetalheCopiaNaPrimeiraVez(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}

	if repo.salvos != 1 {
		t.Fatalf("salvos = %d, quer 1", repo.salvos)
	}
	salvo := repo.albuns[clubeMBID]
	if salvo.album.ReleaseMBID == nil || *salvo.album.ReleaseMBID != edicao1972 {
		t.Fatalf("edição escolhida = %v, quer a oficial mais antiga com data", salvo.album.ReleaseMBID)
	}
	if !salvo.album.SincronizadoEm.Equal(agoraTeste) {
		t.Fatalf("sincronizadoEm = %v", salvo.album.SincronizadoEm)
	}
	if len(salvo.creditos) != 2 || salvo.creditos[0].NomeOrdenacao != "Nascimento, Milton" || salvo.creditos[0].Juncao != " & " {
		t.Fatalf("créditos = %+v", salvo.creditos)
	}

	if d.Titulo != "Clube da Esquina" || d.Credito != "Milton Nascimento & Lô Borges" || d.TipoPrimario != "Album" {
		t.Fatalf("detalhe = %+v", d)
	}
	if d.Ano == nil || *d.Ano != 1972 || d.DataLancamento == nil || *d.DataLancamento != "1972-03" {
		t.Fatalf("ano = %v, data = %v", d.Ano, d.DataLancamento)
	}
	if want := []ArtistaCreditado{{MBID: miltonMBID, Nome: "Milton Nascimento"}, {MBID: loMBID, Nome: "Lô Borges"}}; !reflect.DeepEqual(d.Artistas, want) {
		t.Fatalf("artistas = %+v", d.Artistas)
	}
	if len(d.Faixas) != 2 || d.Faixas[0].Titulo != "Tudo que você podia ser" || *d.Faixas[0].DuracaoMs != 178000 ||
		d.Faixas[1].Disco != 2 || d.Faixas[1].DuracaoMs != nil {
		t.Fatalf("faixas = %+v", d.Faixas)
	}
	if d.TiposSecundarios == nil {
		t.Fatal("tiposSecundarios nil vira null no JSON")
	}
}

func TestDetalheSemEdicaoOficial(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	delete(mb.releases, clubeMBID.String())
	d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}
	if d.Faixas == nil || len(d.Faixas) != 0 || repo.albuns[clubeMBID].album.ReleaseMBID != nil {
		t.Fatalf("faixas = %v, edição = %v", d.Faixas, repo.albuns[clubeMBID].album.ReleaseMBID)
	}
}

func TestDetalheCopiaRecenteNaoChamaMusicBrainz(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	repo.albuns[clubeMBID] = copiaDoClube(agoraTeste.Add(-validadeCopia + time.Hour))
	d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}
	if mb.chamadas != 0 || d.Titulo != "Clube da Esquina (cópia)" {
		t.Fatalf("chamadas = %d, título = %q", mb.chamadas, d.Titulo)
	}
}

func TestDetalheCopiaVelhaSincroniza(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	repo.albuns[clubeMBID] = copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))
	d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}
	if repo.salvos != 1 || d.Titulo != "Clube da Esquina" {
		t.Fatalf("salvos = %d, título = %q", repo.salvos, d.Titulo)
	}
}

func TestDetalheMusicBrainzFalha(t *testing.T) {
	velha := agoraTeste.Add(-validadeCopia - time.Hour)
	casos := []struct {
		nome     string
		erro     error
		temCopia bool
		querErro error
	}{
		{"fora, sem cópia", musicbrainz.ErrIndisponivel, false, ErrCatalogoIndisponivel},
		{"fora, com cópia", musicbrainz.ErrIndisponivel, true, nil},
		{"não encontrado, sem cópia", musicbrainz.ErrNaoEncontrado, false, ErrAlbumNaoEncontrado},
		{"não encontrado, com cópia", musicbrainz.ErrNaoEncontrado, true, nil},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			repo, mb := novoRepoFalso(), novoMBFalso()
			mb.erro = c.erro
			if c.temCopia {
				repo.albuns[clubeMBID] = copiaDoClube(velha)
			}
			d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
			if c.querErro != nil {
				if !errors.Is(err, c.querErro) {
					t.Fatalf("erro = %v, quer %v", err, c.querErro)
				}
				return
			}
			if err != nil || d.Titulo != "Clube da Esquina (cópia)" || repo.salvos != 0 {
				t.Fatalf("erro = %v, título = %q, salvos = %d", err, d.Titulo, repo.salvos)
			}
		})
	}
}

func TestDetalheTipoNaoAceito(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	rg := clubeDaEsquina()
	rg.TipoPrimario = "Single"
	mb.releaseGroups[clubeMBID.String()] = rg
	_, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
	if !errors.Is(err, ErrAlbumNaoEncontrado) || repo.salvos != 0 {
		t.Fatalf("erro = %v, salvos = %d", err, repo.salvos)
	}
}

func TestDetalheTipoNaoAceitoComCopia(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	rg := clubeDaEsquina()
	rg.TipoPrimario = "Single"
	mb.releaseGroups[clubeMBID.String()] = rg
	repo.albuns[clubeMBID] = copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))
	d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), clubeMBID.String())
	if err != nil || d.Titulo != "Clube da Esquina (cópia)" || repo.salvos != 0 {
		t.Fatalf("erro = %v, título = %q, salvos = %d", err, d.Titulo, repo.salvos)
	}
}

func TestDetalheMesclado(t *testing.T) {
	antigo := uuid.MustParse("c0000000-0000-4000-8000-00000000a1d0")

	t.Run("troca o mbid da cópia", func(t *testing.T) {
		repo, mb := novoRepoFalso(), novoMBFalso()
		// O MusicBrainz responde pelo mbid antigo com o álbum de mbid novo.
		mb.releaseGroups[antigo.String()] = clubeDaEsquina()
		copia := copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))
		copia.album.MBID = antigo
		repo.albuns[antigo] = copia

		d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), antigo.String())
		if err != nil {
			t.Fatal(err)
		}
		if want := [][2]uuid.UUID{{antigo, clubeMBID}}; !reflect.DeepEqual(repo.trocas, want) {
			t.Fatalf("trocas = %v", repo.trocas)
		}
		if d.MBID != clubeMBID || repo.albuns[clubeMBID].album.Titulo != "Clube da Esquina" {
			t.Fatalf("mbid = %v, salvo = %+v", d.MBID, repo.albuns[clubeMBID])
		}
	})

	t.Run("mbid novo já copiado e recente", func(t *testing.T) {
		repo, mb := novoRepoFalso(), novoMBFalso()
		mb.releaseGroups[antigo.String()] = clubeDaEsquina()
		repo.albuns[clubeMBID] = copiaDoClube(agoraTeste)

		d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), antigo.String())
		if err != nil {
			t.Fatal(err)
		}
		if d.MBID != clubeMBID || d.Titulo != "Clube da Esquina (cópia)" || repo.salvos != 0 || len(repo.trocas) != 0 {
			t.Fatalf("detalhe = %+v, salvos = %d, trocas = %v", d, repo.salvos, repo.trocas)
		}
	})

	t.Run("MusicBrainz cai no meio: não troca e devolve a cópia antiga", func(t *testing.T) {
		repo, mb := novoRepoFalso(), novoMBFalso()
		mb.releaseGroups[antigo.String()] = clubeDaEsquina()
		mb.erroReleases = musicbrainz.ErrIndisponivel
		copia := copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))
		copia.album.MBID = antigo
		repo.albuns[antigo] = copia

		d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), antigo.String())
		if err != nil {
			t.Fatal(err)
		}
		if d.MBID != antigo || len(repo.trocas) != 0 || repo.salvos != 0 {
			t.Fatalf("mbid = %v, trocas = %v, salvos = %d", d.MBID, repo.trocas, repo.salvos)
		}
	})

	t.Run("MusicBrainz cai no meio: devolve a cópia velha do mbid novo", func(t *testing.T) {
		repo, mb := novoRepoFalso(), novoMBFalso()
		mb.releaseGroups[antigo.String()] = clubeDaEsquina()
		mb.erroReleases = musicbrainz.ErrIndisponivel
		repo.albuns[clubeMBID] = copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))

		d, err := novoServiceTeste(t, repo, mb).Detalhe(t.Context(), antigo.String())
		if err != nil {
			t.Fatal(err)
		}
		if d.MBID != clubeMBID || d.Titulo != "Clube da Esquina (cópia)" {
			t.Fatalf("detalhe = %+v", d)
		}
	})
}

func TestGarantirDevolveOIDDaCopia(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	s := novoServiceTeste(t, repo, mb)

	novo, err := s.Garantir(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}
	if novo.ID == uuid.Nil || novo.ID != repo.albuns[clubeMBID].album.ID || novo.Titulo != "Clube da Esquina" || *novo.Ano != 1972 {
		t.Fatalf("copiado = %+v", novo)
	}

	// Com a cópia recente, devolve a mesma sem chamar o MusicBrainz.
	chamadas := mb.chamadas
	deNovo, err := s.Garantir(t.Context(), clubeMBID.String())
	if err != nil || deNovo.ID != novo.ID || mb.chamadas != chamadas {
		t.Fatalf("erro = %v, id = %v, chamadas = %d", err, deNovo.ID, mb.chamadas-chamadas)
	}

	if _, err := s.Garantir(t.Context(), "nao-e-uuid"); !errors.Is(err, ErrAlbumNaoEncontrado) {
		t.Fatalf("mbid inválido: erro = %v", err)
	}
}
