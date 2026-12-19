package catalogo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/musicbrainz"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

const (
	// porPagina é quantos álbuns cada página da busca traz.
	porPagina = 20
	// paginaMax limita até onde a busca vai (1000 resultados). Ninguém folheia além disso, e
	// cada página nova é uma chamada a mais na fila do MusicBrainz.
	paginaMax = 50
	// tamanhoMaxBusca é o limite do texto da busca, em caracteres.
	tamanhoMaxBusca = 100

	// validadeBusca é quanto tempo uma página da busca fica guardada em memória. Catálogo muda
	// pouco, e a fila de 1 chamada por segundo é dividida com todo mundo.
	validadeBusca = 24 * time.Hour
	// buscasMax limita a memória do cache da busca.
	buscasMax = 1000

	// validadeCopia é a idade a partir da qual a cópia do álbum é sincronizada de novo ao abrir
	// o detalhe, para pegar correções feitas no MusicBrainz.
	validadeCopia = 30 * 24 * time.Hour
)

// tiposAceitos são os tipos primários que a Sonora trata como álbum. Single, Broadcast e
// Other ficam de fora.
var tiposAceitos = []string{"Album", "EP"}

type repositorio interface {
	BuscarPorMBID(ctx context.Context, mbid uuid.UUID) (Album, []ArtistaCreditado, bool, error)
	Salvar(ctx context.Context, a Album, creditos []CreditoNovo) (Album, error)
	TrocarMBID(ctx context.Context, antigo, novo uuid.UUID) (bool, error)
	GuardarCapa(ctx context.Context, mbid uuid.UUID, capaID string, versao time.Time) error
	MarcarSemCapa(ctx context.Context, mbid uuid.UUID) error
	AlbunsParaCapa(ctx context.Context) ([]Album, error)
}

type catalogoExterno interface {
	BuscarReleaseGroups(ctx context.Context, texto string, tipos []string, limite, offset int) (musicbrainz.ResultadoBusca, error)
	ReleaseGroup(ctx context.Context, mbid string) (musicbrainz.ReleaseGroup, error)
	ReleasesOficiais(ctx context.Context, releaseGroupMBID string) ([]musicbrainz.Release, error)
	Faixas(ctx context.Context, releaseMBID string) ([]musicbrainz.Faixa, error)
}

// Service tem as regras do catálogo.
type Service struct {
	repo     repositorio
	mb       catalogoExterno
	caa      acervoDeCapas
	dirCapas string
	agora    func() time.Time

	mu     sync.Mutex
	buscas map[string]buscaGuardada
	// filaCapas são os álbuns esperando a capa ser conferida; naFila evita pôr o mesmo álbum
	// duas vezes (protegido por mu).
	filaCapas chan uuid.UUID
	naFila    map[uuid.UUID]bool
}

type buscaGuardada struct {
	pagina PaginaBusca
	expira time.Time
}

// NewService cria o Service. As capas ficam em dirCapas, uma pasta por álbum.
func NewService(repo repositorio, mb catalogoExterno, caa acervoDeCapas, dirCapas string) *Service {
	return &Service{
		repo:      repo,
		mb:        mb,
		caa:       caa,
		dirCapas:  dirCapas,
		agora:     time.Now,
		buscas:    map[string]buscaGuardada{},
		filaCapas: make(chan uuid.UUID, tamanhoFilaCapas),
		naFila:    map[uuid.UUID]bool{},
	}
}

// Buscar procura álbuns e EPs no MusicBrainz pelo título ou pelo artista. Nada é gravado
// no banco: o álbum só é copiado quando alguém abre o detalhe.
func (s *Service) Buscar(ctx context.Context, q, paginaTexto string) (PaginaBusca, error) {
	texto := strings.Join(strings.Fields(q), " ")
	pagina := 1
	erros := validacao.Erros{}
	switch {
	case texto == "":
		erros["q"] = "obrigatorio"
	case utf8.RuneCountInString(texto) > tamanhoMaxBusca:
		erros["q"] = "muitoLongo"
	}
	if paginaTexto != "" {
		n, err := strconv.Atoi(paginaTexto)
		if err != nil || n < 1 || n > paginaMax {
			erros["pagina"] = "foraDoIntervalo"
		}
		pagina = n
	}
	if len(erros) > 0 {
		return PaginaBusca{}, erros
	}

	// A busca do MusicBrainz não diferencia maiúsculas, então o cache também não.
	chave := strings.ToLower(texto) + "\x00" + strconv.Itoa(pagina)
	agora := s.agora()
	if p, ok := s.buscaGuardada(chave, agora); ok {
		return p, nil
	}

	offset := (pagina - 1) * porPagina
	r, err := s.mb.BuscarReleaseGroups(ctx, texto, tiposAceitos, porPagina, offset)
	if err != nil {
		if errors.Is(err, musicbrainz.ErrIndisponivel) {
			return PaginaBusca{}, fmt.Errorf("%w: %w", ErrCatalogoIndisponivel, err)
		}
		return PaginaBusca{}, fmt.Errorf("buscar no MusicBrainz: %w", err)
	}

	p := PaginaBusca{
		Itens:   make([]AlbumResumo, 0, len(r.ReleaseGroups)),
		Pagina:  pagina,
		TemMais: offset+len(r.ReleaseGroups) < r.Total && pagina < paginaMax,
	}
	for _, rg := range r.ReleaseGroups {
		mbid, err := uuid.Parse(rg.MBID)
		// A consulta já filtra o tipo, mas a busca do MusicBrainz é por relevância e pode
		// deixar passar algo; o que não é álbum nem EP não aparece.
		if err != nil || !slices.Contains(tiposAceitos, rg.TipoPrimario) {
			continue
		}
		p.Itens = append(p.Itens, AlbumResumo{
			MBID:             mbid,
			Titulo:           rg.Titulo,
			Credito:          creditoDe(rg.Creditos),
			Ano:              anoDe(rg.DataLancamento),
			TipoPrimario:     rg.TipoPrimario,
			TiposSecundarios: rg.TiposSecundarios,
			// A busca não consulta o banco: a capa vem sempre do Cover Art Archive.
			CapaURL: CapaURL(mbid, nil, nil),
		})
	}
	s.guardarBusca(chave, p, agora)
	return p, nil
}

func (s *Service) buscaGuardada(chave string, agora time.Time) (PaginaBusca, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buscas[chave]
	if !ok || agora.After(b.expira) {
		return PaginaBusca{}, false
	}
	return b.pagina, true
}

func (s *Service) guardarBusca(chave string, p PaginaBusca, agora time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.buscas) >= buscasMax {
		for k, b := range s.buscas {
			if agora.After(b.expira) {
				delete(s.buscas, k)
			}
		}
	}
	// Ainda cheio: abre espaço tirando uma busca qualquer (a ordem de um map é aleatória).
	for k := range s.buscas {
		if len(s.buscas) < buscasMax {
			break
		}
		delete(s.buscas, k)
	}
	s.buscas[chave] = buscaGuardada{pagina: p, expira: agora.Add(validadeBusca)}
}

// Detalhe devolve o álbum com artistas e faixas. Na primeira vez, copia do MusicBrainz; se a
// cópia tem mais de 30 dias, sincroniza de novo. Se o MusicBrainz falhar e já houver cópia,
// devolve a cópia: melhor um dado um pouco velho do que erro.
func (s *Service) Detalhe(ctx context.Context, mbidTexto string) (Detalhe, error) {
	c, err := s.copiaAtual(ctx, mbidTexto)
	if err != nil {
		return Detalhe{}, err
	}
	return detalheDe(c.album, c.artistas), nil
}

// AlbumCopiado é um álbum que já tem cópia local, com o id interno para outro domínio
// apontar para ele (uma escuta, por exemplo). TemCapa e CapaVersao servem para montar a
// CapaURL.
type AlbumCopiado struct {
	ID         uuid.UUID
	MBID       uuid.UUID
	Titulo     string
	Credito    string
	Ano        *int
	TemCapa    *bool
	CapaVersao *time.Time
}

// Garantir faz o mesmo que abrir o detalhe (copia na primeira vez, sincroniza a cópia velha,
// usa a cópia se o MusicBrainz falhar) e devolve o álbum com o id interno.
func (s *Service) Garantir(ctx context.Context, mbidTexto string) (AlbumCopiado, error) {
	c, err := s.copiaAtual(ctx, mbidTexto)
	if err != nil {
		return AlbumCopiado{}, err
	}
	a := c.album
	return AlbumCopiado{
		ID: a.ID, MBID: a.MBID, Titulo: a.Titulo, Credito: a.Credito, Ano: a.Ano,
		TemCapa: a.TemCapa, CapaVersao: a.CapaVersao,
	}, nil
}

type copiaLocal struct {
	album    Album
	artistas []ArtistaCreditado
}

// copiaAtual acha a cópia local do álbum, copiando ou sincronizando do MusicBrainz quando
// precisa.
func (s *Service) copiaAtual(ctx context.Context, mbidTexto string) (copiaLocal, error) {
	mbid, err := uuid.Parse(mbidTexto)
	if err != nil {
		return copiaLocal{}, ErrAlbumNaoEncontrado
	}

	copia, artistas, temCopia, err := s.repo.BuscarPorMBID(ctx, mbid)
	if err != nil {
		return copiaLocal{}, err
	}
	agora := s.agora()
	if temCopia && agora.Sub(copia.SincronizadoEm) < validadeCopia {
		return copiaLocal{copia, artistas}, nil
	}

	// reserva é o que responder se o MusicBrainz falhar no meio do caminho: a cópia que já
	// existe, mesmo velha.
	var reserva *copiaLocal
	if temCopia {
		reserva = &copiaLocal{copia, artistas}
	}
	semMusicBrainz := func(err error) (copiaLocal, error) {
		switch {
		case reserva != nil && (errors.Is(err, musicbrainz.ErrIndisponivel) || errors.Is(err, musicbrainz.ErrNaoEncontrado)):
			return *reserva, nil
		case errors.Is(err, musicbrainz.ErrNaoEncontrado):
			return copiaLocal{}, ErrAlbumNaoEncontrado
		case errors.Is(err, musicbrainz.ErrIndisponivel):
			return copiaLocal{}, fmt.Errorf("%w: %w", ErrCatalogoIndisponivel, err)
		default:
			return copiaLocal{}, fmt.Errorf("sincronizar álbum com o MusicBrainz: %w", err)
		}
	}

	rg, err := s.mb.ReleaseGroup(ctx, mbid.String())
	if err != nil {
		return semMusicBrainz(err)
	}
	if !slices.Contains(tiposAceitos, rg.TipoPrimario) {
		// O tipo mudou no MusicBrainz depois da cópia: a cópia continua valendo, porque pode
		// haver escutas apontando para ela.
		return semMusicBrainz(musicbrainz.ErrNaoEncontrado)
	}
	mbidAtual, err := uuid.Parse(rg.MBID)
	if err != nil {
		return copiaLocal{}, fmt.Errorf("mbid inválido vindo do MusicBrainz %q: %w", rg.MBID, err)
	}

	// O MusicBrainz responde pelo mbid novo quando o álbum foi mesclado em outro. Se o novo
	// já tem cópia, é ela que vale daqui em diante.
	trocarMBID := false
	if mbidAtual != mbid {
		outra, artistasOutra, temOutra, err := s.repo.BuscarPorMBID(ctx, mbidAtual)
		if err != nil {
			return copiaLocal{}, err
		}
		if temOutra {
			c := copiaLocal{outra, artistasOutra}
			if agora.Sub(outra.SincronizadoEm) < validadeCopia {
				return c, nil
			}
			reserva = &c
		}
		trocarMBID = temCopia && !temOutra
	}

	novo := Album{
		MBID:             mbidAtual,
		Titulo:           rg.Titulo,
		Credito:          creditoDe(rg.Creditos),
		TipoPrimario:     rg.TipoPrimario,
		TiposSecundarios: rg.TiposSecundarios,
		Ano:              anoDe(rg.DataLancamento),
		Faixas:           faixas{},
		SincronizadoEm:   agora,
	}
	if rg.DataLancamento != "" {
		novo.DataLancamento = &rg.DataLancamento
	}

	releases, err := s.mb.ReleasesOficiais(ctx, rg.MBID)
	if err != nil {
		return semMusicBrainz(err)
	}
	// As faixas vêm da edição oficial mais antiga, que é a mais próxima do álbum como saiu.
	// Edição sem data vai para o fim.
	if len(releases) > 0 {
		escolhida := slices.MinFunc(releases, func(a, b musicbrainz.Release) int {
			if (a.Data == "") != (b.Data == "") {
				if a.Data == "" {
					return 1
				}
				return -1
			}
			return cmp.Compare(a.Data, b.Data)
		})
		releaseMBID, err := uuid.Parse(escolhida.MBID)
		if err != nil {
			return copiaLocal{}, fmt.Errorf("mbid de edição inválido vindo do MusicBrainz %q: %w", escolhida.MBID, err)
		}
		lista, err := s.mb.Faixas(ctx, escolhida.MBID)
		if err != nil {
			return semMusicBrainz(err)
		}
		novo.ReleaseMBID = &releaseMBID
		for _, f := range lista {
			novo.Faixas = append(novo.Faixas, Faixa(f))
		}
	}

	creditos := make([]CreditoNovo, 0, len(rg.Creditos))
	artistasNovo := make([]ArtistaCreditado, 0, len(rg.Creditos))
	for _, c := range rg.Creditos {
		artistaMBID, err := uuid.Parse(c.ArtistaMBID)
		if err != nil {
			return copiaLocal{}, fmt.Errorf("mbid de artista inválido vindo do MusicBrainz %q: %w", c.ArtistaMBID, err)
		}
		creditos = append(creditos, CreditoNovo{
			ArtistaMBID:   artistaMBID,
			Nome:          c.Nome,
			NomeOrdenacao: c.NomeOrdenacao,
			NomeCreditado: c.NomeCreditado,
			Juncao:        c.Juncao,
		})
		artistasNovo = append(artistasNovo, ArtistaCreditado{MBID: artistaMBID, Nome: c.NomeCreditado})
	}

	// A troca só acontece com a sincronização completa em mãos: se o MusicBrainz falhar no
	// meio, a cópia continua achável pelo mbid antigo.
	if trocarMBID {
		trocou, err := s.repo.TrocarMBID(ctx, mbid, mbidAtual)
		if err != nil {
			return copiaLocal{}, err
		}
		// As imagens do mbid antigo não valem mais. Se outra request criou a cópia do mbid
		// novo antes, a linha antiga continua com a capa dela, e as imagens ficam. Se não der
		// para apagar, só sobra lixo no disco: não é motivo para falhar a request.
		if trocou {
			_ = os.RemoveAll(filepath.Join(s.dirCapas, mbid.String()))
		}
	}
	if novo, err = s.repo.Salvar(ctx, novo, creditos); err != nil {
		return copiaLocal{}, err
	}
	// Cópia nova ou sincronizada: a capa é conferida em segundo plano, e até lá a capaUrl
	// continua como estava.
	s.enfileirarCapa(novo.MBID)
	return copiaLocal{novo, artistasNovo}, nil
}

func detalheDe(a Album, artistas []ArtistaCreditado) Detalhe {
	if artistas == nil {
		artistas = []ArtistaCreditado{}
	}
	tipos := []string(a.TiposSecundarios)
	if tipos == nil {
		tipos = []string{}
	}
	f := []Faixa(a.Faixas)
	if f == nil {
		f = []Faixa{}
	}
	return Detalhe{
		MBID:             a.MBID,
		Titulo:           a.Titulo,
		Credito:          a.Credito,
		Artistas:         artistas,
		Ano:              a.Ano,
		DataLancamento:   a.DataLancamento,
		TipoPrimario:     a.TipoPrimario,
		TiposSecundarios: tipos,
		Faixas:           f,
		CapaURL:          CapaURL(a.MBID, a.TemCapa, a.CapaVersao),
	}
}

// creditoDe junta o crédito como aparece no álbum: "Milton Nascimento & Lô Borges".
func creditoDe(creditos []musicbrainz.Credito) string {
	var b strings.Builder
	for _, c := range creditos {
		b.WriteString(c.NomeCreditado)
		b.WriteString(c.Juncao)
	}
	return b.String()
}

// anoDe tira o ano de uma data do MusicBrainz ("1972", "1972-03" ou "1972-03-15").
func anoDe(data string) *int {
	if len(data) < 4 {
		return nil
	}
	ano, err := strconv.Atoi(data[:4])
	if err != nil {
		return nil
	}
	return &ano
}
