// Package coverart baixa capas do Cover Art Archive (https://coverartarchive.org), o acervo
// de capas ligado ao MusicBrainz. O endereço da capa frontal de um release group redireciona
// para a imagem no Internet Archive, e o nome do arquivo de destino traz o id da imagem.
package coverart

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const (
	urlBase = "https://coverartarchive.org"
	// tempoMaxChamada é generoso porque o Internet Archive costuma demorar, e quem espera é a
	// fila de capas em segundo plano, não uma request.
	tempoMaxChamada = 30 * time.Second
	// tamanhoMaxImagem protege contra uma resposta inesperadamente grande. As miniaturas de
	// 250 e 500 px têm poucas dezenas de KB.
	tamanhoMaxImagem = 5 << 20 // 5 MB
)

// ErrSemCapa quer dizer que o release group não tem capa frontal no Cover Art Archive.
var ErrSemCapa = errors.New("álbum sem capa no Cover Art Archive")

// idDaImagem acha o id no nome do arquivo para onde o front-250 redireciona:
// mbid-<release>-<id>_thumb250.jpg.
var idDaImagem = regexp.MustCompile(`-(\d+)_thumb250\.jpg$`)

// Cliente fala com o Cover Art Archive.
type Cliente struct {
	http            *http.Client
	semRedirecionar *http.Client
	userAgent       string
}

// New cria o Cliente. versao e contato vão no User-Agent ("Sonora/0.1.0 ( contato )"), o mesmo
// das chamadas ao MusicBrainz, para o acervo saber quem chama.
func New(versao, contato string) *Cliente {
	return &Cliente{
		http: &http.Client{Timeout: tempoMaxChamada},
		semRedirecionar: &http.Client{
			Timeout: tempoMaxChamada,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		userAgent: fmt.Sprintf("Sonora/%s ( %s )", versao, contato),
	}
}

// Capa é a capa frontal de um release group.
type Capa struct {
	// ID identifica a imagem: muda quando a capa frontal do álbum é trocada no acervo.
	ID     string
	URL250 string
	URL500 string
}

// Capa descobre a capa frontal do release group sem baixar a imagem. Devolve ErrSemCapa se
// não houver.
func (c *Cliente) Capa(ctx context.Context, releaseGroupMBID string) (Capa, error) {
	base := urlBase + "/release-group/" + url.PathEscape(releaseGroupMBID)
	resp, err := c.get(ctx, c.semRedirecionar, base+"/front-250")
	if err != nil {
		return Capa{}, err
	}
	_ = resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Capa{}, ErrSemCapa
	case resp.StatusCode < 300 || resp.StatusCode > 399:
		return Capa{}, fmt.Errorf("cover art archive: status %d", resp.StatusCode)
	}
	destino, err := resp.Location()
	if err != nil {
		return Capa{}, fmt.Errorf("cover art archive: redirecionamento sem destino: %w", err)
	}
	if destino.Scheme != "https" {
		return Capa{}, fmt.Errorf("cover art archive: redirecionamento para %q", destino)
	}
	// Se o nome do arquivo mudar de formato, o endereço inteiro serve de id: ele também muda
	// quando a capa é trocada.
	id := destino.String()
	if m := idDaImagem.FindStringSubmatch(destino.Path); m != nil {
		id = m[1]
	}
	return Capa{ID: id, URL250: destino.String(), URL500: base + "/front-500"}, nil
}

// Baixar busca a imagem no endereço, seguindo os redirecionamentos, e confere que é um JPEG.
func (c *Cliente) Baixar(ctx context.Context, endereco string) ([]byte, error) {
	resp, err := c.get(ctx, c.http, endereco)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("baixar capa: status %d", resp.StatusCode)
	}
	img, err := io.ReadAll(io.LimitReader(resp.Body, tamanhoMaxImagem+1))
	if err != nil {
		return nil, fmt.Errorf("baixar capa: %w", err)
	}
	if len(img) > tamanhoMaxImagem {
		return nil, errors.New("baixar capa: imagem maior que o limite")
	}
	// A API serve a imagem como image/jpeg; qualquer outra coisa não é guardada.
	if tipo := http.DetectContentType(img); tipo != "image/jpeg" {
		return nil, fmt.Errorf("baixar capa: conteúdo %q em vez de JPEG", tipo)
	}
	return img, nil
}

func (c *Cliente) get(ctx context.Context, cliente *http.Client, endereco string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endereco, nil)
	if err != nil {
		return nil, fmt.Errorf("cover art archive: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := cliente.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cover art archive: %w", err)
	}
	return resp, nil
}
