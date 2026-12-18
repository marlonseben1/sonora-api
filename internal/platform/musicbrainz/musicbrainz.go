// Package musicbrainz fala com a API pública do MusicBrainz (https://musicbrainz.org/doc/MusicBrainz_API).
// As regras de uso deles valem para a API inteira, e não por request: no máximo 1 chamada
// por segundo e um User-Agent que identifique a aplicação com um contato. Por isso existe
// um Cliente só, criado no boot, com uma fila única na frente de todas as chamadas.
package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const (
	urlBase = "https://musicbrainz.org/ws/2"
	// esperaMaxFila é o máximo que uma chamada espera a vez dela na fila. Acima disso, o
	// MusicBrainz é tratado como indisponível: melhor responder logo do que prender a request.
	esperaMaxFila = 10 * time.Second
	// tempoMaxChamada limita cada chamada depois que ela sai da fila.
	tempoMaxChamada = 5 * time.Second
	// tentativasMax é quantas vezes uma chamada é feita quando o MusicBrainz responde 5xx ou a
	// rede falha. Cada nova tentativa espera a vez na fila, como qualquer chamada.
	tentativasMax = 3
	// tamanhoMaxResposta protege contra uma resposta inesperadamente grande.
	tamanhoMaxResposta = 8 << 20 // 8 MB
)

var (
	// ErrNaoEncontrado quer dizer que o MusicBrainz não tem esse MBID.
	ErrNaoEncontrado = errors.New("não encontrado no MusicBrainz")
	// ErrIndisponivel cobre fila cheia, tempo esgotado, falha de rede e qualquer resposta
	// inesperada (5xx, 403 de User-Agent bloqueado, JSON que não dá para ler).
	ErrIndisponivel = errors.New("MusicBrainz indisponível")
)

// Cliente faz as chamadas ao MusicBrainz respeitando o limite de 1 por segundo.
type Cliente struct {
	http      *http.Client
	userAgent string
	fila      *rate.Limiter
}

// New cria o Cliente. versao e contato vão no User-Agent ("Sonora/0.1.0 ( contato )"), que
// o MusicBrainz exige para identificar quem chama e a quem avisar se algo sair do normal.
func New(versao, contato string) *Cliente {
	return &Cliente{
		http:      &http.Client{Timeout: tempoMaxChamada},
		userAgent: fmt.Sprintf("Sonora/%s ( %s )", versao, contato),
		fila:      rate.NewLimiter(rate.Every(time.Second), 1),
	}
}

// Credito é um artista no crédito de um álbum, na ordem em que aparece.
type Credito struct {
	ArtistaMBID   string
	Nome          string // nome do artista no MusicBrainz
	NomeOrdenacao string // "Beatles, The"
	NomeCreditado string // como aparece neste álbum
	Juncao        string // o que vem depois deste artista no crédito (" & ", " feat. ")
}

// ReleaseGroup é a obra (o álbum), acima das edições.
type ReleaseGroup struct {
	MBID             string
	Titulo           string
	TipoPrimario     string
	TiposSecundarios []string
	DataLancamento   string // "AAAA", "AAAA-MM", "AAAA-MM-DD" ou ""
	Creditos         []Credito
}

// Release é uma edição de um release group.
type Release struct {
	MBID string
	Data string // mesmo formato de DataLancamento
}

// Faixa é uma faixa de uma edição.
type Faixa struct {
	Disco     int
	Posicao   int
	Titulo    string
	DuracaoMs *int // nem toda faixa tem duração cadastrada
}

// ResultadoBusca é uma página da busca, com o total de resultados para saber se há mais.
type ResultadoBusca struct {
	ReleaseGroups []ReleaseGroup
	Total         int
}

// BuscarReleaseGroups procura release groups cujo título ou artista contenha todas as
// palavras do texto, só dos tipos primários pedidos, na ordem de relevância do MusicBrainz.
func (c *Cliente) BuscarReleaseGroups(ctx context.Context, texto string, tipos []string, limite, offset int) (ResultadoBusca, error) {
	var resp struct {
		Count         int                `json:"count"`
		ReleaseGroups []releaseGroupJSON `json:"release-groups"`
	}
	q := url.Values{
		"query":  {consulta(texto, tipos)},
		"limit":  {fmt.Sprint(limite)},
		"offset": {fmt.Sprint(offset)},
	}
	if err := c.get(ctx, "/release-group", q, &resp); err != nil {
		return ResultadoBusca{}, err
	}
	r := ResultadoBusca{Total: resp.Count}
	for _, rg := range resp.ReleaseGroups {
		r.ReleaseGroups = append(r.ReleaseGroups, rg.converter())
	}
	return r, nil
}

// ReleaseGroup busca um release group com o crédito. Se o MBID foi mesclado em outro no
// MusicBrainz, o resultado vem com o MBID novo.
func (c *Cliente) ReleaseGroup(ctx context.Context, mbid string) (ReleaseGroup, error) {
	var rg releaseGroupJSON
	if err := c.get(ctx, "/release-group/"+url.PathEscape(mbid), url.Values{"inc": {"artist-credits"}}, &rg); err != nil {
		return ReleaseGroup{}, err
	}
	return rg.converter(), nil
}

// ReleasesOficiais lista até 100 edições oficiais do release group.
func (c *Cliente) ReleasesOficiais(ctx context.Context, releaseGroupMBID string) ([]Release, error) {
	var resp struct {
		Releases []struct {
			ID   string `json:"id"`
			Date string `json:"date"`
		} `json:"releases"`
	}
	q := url.Values{"release-group": {releaseGroupMBID}, "status": {"official"}, "limit": {"100"}}
	if err := c.get(ctx, "/release", q, &resp); err != nil {
		return nil, err
	}
	releases := make([]Release, 0, len(resp.Releases))
	for _, r := range resp.Releases {
		releases = append(releases, Release{MBID: r.ID, Data: r.Date})
	}
	return releases, nil
}

// Faixas lista as faixas de uma edição, disco por disco.
func (c *Cliente) Faixas(ctx context.Context, releaseMBID string) ([]Faixa, error) {
	var resp struct {
		Media []struct {
			Position int `json:"position"`
			Tracks   []struct {
				Position int    `json:"position"`
				Title    string `json:"title"`
				Length   *int   `json:"length"`
			} `json:"tracks"`
		} `json:"media"`
	}
	if err := c.get(ctx, "/release/"+url.PathEscape(releaseMBID), url.Values{"inc": {"recordings"}}, &resp); err != nil {
		return nil, err
	}
	var faixas []Faixa
	for _, m := range resp.Media {
		for _, t := range m.Tracks {
			faixas = append(faixas, Faixa{Disco: m.Position, Posicao: t.Position, Titulo: t.Title, DuracaoMs: t.Length})
		}
	}
	return faixas, nil
}

func (c *Cliente) get(ctx context.Context, caminho string, q url.Values, destino any) error {
	q.Set("fmt", "json")
	endereco := urlBase + caminho + "?" + q.Encode()

	// tentar faz uma chamada, com a espera na fila. repetir diz se vale tentar de novo: só
	// para 5xx e falha de rede, que costumam passar logo.
	tentar := func() (repetir bool, err error) {
		espera, cancelar := context.WithTimeout(ctx, esperaMaxFila)
		defer cancelar()
		// Wait já desiste na hora se a vez não chegaria dentro do prazo, sem ficar esperando à toa.
		if err := c.fila.Wait(espera); err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			return false, fmt.Errorf("%w: fila cheia", ErrIndisponivel)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endereco, nil)
		if err != nil {
			return false, fmt.Errorf("montar request ao MusicBrainz: %w", err)
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")

		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			return true, fmt.Errorf("%w: %w", ErrIndisponivel, err)
		}
		defer func() { _ = resp.Body.Close() }()

		switch {
		case resp.StatusCode == http.StatusOK:
		case resp.StatusCode == http.StatusNotFound:
			return false, ErrNaoEncontrado
		case resp.StatusCode >= 500:
			// 503 é como o MusicBrainz avisa que o limite dele encheu. O limite é global (vale
			// para todos os clientes deles juntos), então acontece mesmo respeitando 1 por segundo.
			return true, fmt.Errorf("%w: status %d em %s", ErrIndisponivel, resp.StatusCode, caminho)
		default:
			// Qualquer outra resposta é inesperada (403 de User-Agent bloqueado, por exemplo), e
			// para quem chama dá no mesmo: não deu para consultar.
			return false, fmt.Errorf("%w: status %d em %s", ErrIndisponivel, resp.StatusCode, caminho)
		}

		if err := json.NewDecoder(io.LimitReader(resp.Body, tamanhoMaxResposta)).Decode(destino); err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			// Inclui o tempo esgotado no meio da leitura do corpo.
			return false, fmt.Errorf("%w: ler resposta em %s: %w", ErrIndisponivel, caminho, err)
		}
		return false, nil
	}

	var err error
	for range tentativasMax {
		var repetir bool
		if repetir, err = tentar(); !repetir {
			return err
		}
	}
	return err
}

type releaseGroupJSON struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	PrimaryType      string   `json:"primary-type"`
	SecondaryTypes   []string `json:"secondary-types"`
	FirstReleaseDate string   `json:"first-release-date"`
	ArtistCredit     []struct {
		Name       string `json:"name"`
		JoinPhrase string `json:"joinphrase"`
		Artist     struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			SortName string `json:"sort-name"`
		} `json:"artist"`
	} `json:"artist-credit"`
}

func (rg releaseGroupJSON) converter() ReleaseGroup {
	r := ReleaseGroup{
		MBID:             rg.ID,
		Titulo:           rg.Title,
		TipoPrimario:     rg.PrimaryType,
		TiposSecundarios: rg.SecondaryTypes,
		DataLancamento:   rg.FirstReleaseDate,
	}
	if r.TiposSecundarios == nil {
		r.TiposSecundarios = []string{}
	}
	for _, ac := range rg.ArtistCredit {
		r.Creditos = append(r.Creditos, Credito{
			ArtistaMBID:   ac.Artist.ID,
			Nome:          ac.Artist.Name,
			NomeOrdenacao: ac.Artist.SortName,
			NomeCreditado: ac.Name,
			Juncao:        ac.JoinPhrase,
		})
	}
	return r
}

// consulta monta a busca na sintaxe do MusicBrainz (Lucene): cada palavra precisa aparecer
// no título ou no nome do artista, e o tipo primário precisa ser um dos pedidos.
// "abbey road beatles" → (releasegroup:abbey OR artist:abbey) AND ... AND (primarytype:album OR primarytype:ep)
func consulta(texto string, tipos []string) string {
	var partes []string
	for _, palavra := range strings.Fields(strings.ToLower(texto)) {
		p := escaparLucene(palavra)
		partes = append(partes, "(releasegroup:"+p+" OR artist:"+p+")")
	}
	var filtros []string
	for _, t := range tipos {
		filtros = append(filtros, "primarytype:"+escaparLucene(strings.ToLower(t)))
	}
	if len(filtros) > 0 {
		partes = append(partes, "("+strings.Join(filtros, " OR ")+")")
	}
	return strings.Join(partes, " AND ")
}

// escaparLucene neutraliza os caracteres especiais da sintaxe de busca, para o texto da
// pessoa ser sempre procurado como texto (e nunca virar operador, curinga ou campo).
var escaparLucene = strings.NewReplacer(
	`\`, `\\`, `+`, `\+`, `-`, `\-`, `&`, `\&`, `|`, `\|`, `!`, `\!`, `(`, `\(`, `)`, `\)`,
	`{`, `\{`, `}`, `\}`, `[`, `\[`, `]`, `\]`, `^`, `\^`, `"`, `\"`, `~`, `\~`, `*`, `\*`,
	`?`, `\?`, `:`, `\:`, `/`, `\/`,
).Replace
