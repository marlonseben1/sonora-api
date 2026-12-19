// Package catalogo cuida dos álbuns: a busca no MusicBrainz e a cópia local de cada álbum
// aberto. Não conhece usuário nem escuta.
package catalogo

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Album é a cópia local de um release group do MusicBrainz.
type Album struct {
	ID               uuid.UUID  `gorm:"column:id"`
	MBID             uuid.UUID  `gorm:"column:mbid"`
	Titulo           string     `gorm:"column:titulo"`
	Credito          string     `gorm:"column:credito"`
	TipoPrimario     string     `gorm:"column:tipo_primario"`
	TiposSecundarios textos     `gorm:"column:tipos_secundarios"`
	DataLancamento   *string    `gorm:"column:data_lancamento"`
	Ano              *int       `gorm:"column:ano"`
	ReleaseMBID      *uuid.UUID `gorm:"column:release_mbid"`
	Faixas           faixas     `gorm:"column:faixas"`
	SincronizadoEm   time.Time  `gorm:"column:sincronizado_em"`
	// TemCapa é nil enquanto o Cover Art Archive não foi consultado.
	TemCapa *bool   `gorm:"column:tem_capa"`
	CapaID  *string `gorm:"column:capa_id"`
	// CapaVersao é quando a capa guardada mudou pela última vez; nil se ainda não foi guardada.
	CapaVersao *time.Time `gorm:"column:capa_versao"`
}

// TableName diz ao GORM o nome da tabela.
func (Album) TableName() string { return "albuns" }

// CreditoNovo é um artista do crédito como veio do MusicBrainz, pronto para gravar.
type CreditoNovo struct {
	ArtistaMBID   uuid.UUID
	Nome          string
	NomeOrdenacao string
	NomeCreditado string
	Juncao        string
}

// ArtistaCreditado é um artista do crédito como o site recebe.
type ArtistaCreditado struct {
	MBID uuid.UUID `json:"mbid" gorm:"column:mbid"`
	Nome string    `json:"nome" gorm:"column:nome"` // como aparece neste álbum
} //	@name	ArtistaCreditado

// Faixa é uma faixa da edição escolhida para o álbum.
type Faixa struct {
	Disco     int    `json:"disco"`
	Posicao   int    `json:"posicao"`
	Titulo    string `json:"titulo"`
	DuracaoMs *int   `json:"duracaoMs" extensions:"x-nullable"`
} //	@name	Faixa

// AlbumResumo é um álbum na lista da busca.
type AlbumResumo struct {
	MBID             uuid.UUID `json:"mbid"`
	Titulo           string    `json:"titulo"`
	Credito          string    `json:"credito"`
	Ano              *int      `json:"ano" extensions:"x-nullable"`
	TipoPrimario     string    `json:"tipoPrimario" enums:"Album,EP"`
	TiposSecundarios []string  `json:"tiposSecundarios"`
	CapaURL          *string   `json:"capaUrl" extensions:"x-nullable"`
} //	@name	AlbumResumo

// PaginaBusca é uma página de resultados da busca.
type PaginaBusca struct {
	Itens   []AlbumResumo `json:"itens"`
	Pagina  int           `json:"pagina"`
	TemMais bool          `json:"temMais"`
} //	@name	PaginaBusca

// Detalhe é o álbum completo, com artistas e faixas.
type Detalhe struct {
	MBID             uuid.UUID          `json:"mbid"`
	Titulo           string             `json:"titulo"`
	Credito          string             `json:"credito"`
	Artistas         []ArtistaCreditado `json:"artistas"`
	Ano              *int               `json:"ano" extensions:"x-nullable"`
	DataLancamento   *string            `json:"dataLancamento" extensions:"x-nullable"`
	TipoPrimario     string             `json:"tipoPrimario" enums:"Album,EP"`
	TiposSecundarios []string           `json:"tiposSecundarios"`
	Faixas           []Faixa            `json:"faixas"`
	CapaURL          *string            `json:"capaUrl" extensions:"x-nullable"`
} //	@name	Album

var (
	// ErrAlbumNaoEncontrado quer dizer que o MBID não existe no MusicBrainz, não é de um
	// álbum ou EP, ou está mal formado.
	ErrAlbumNaoEncontrado = errors.New("álbum não encontrado")
	// ErrCatalogoIndisponivel quer dizer que o MusicBrainz falhou e não há cópia local.
	ErrCatalogoIndisponivel = errors.New("catálogo indisponível")
	// ErrCapaNaoEncontrada quer dizer que a capa pedida não está guardada (ainda não foi
	// baixada, o álbum não tem capa ou o tamanho não existe).
	ErrCapaNaoEncontrada = errors.New("capa não encontrada")
)

// faixas é a coluna jsonb albuns.faixas.
type faixas []Faixa

// Value grava as faixas como JSON.
func (f faixas) Value() (driver.Value, error) {
	if f == nil {
		f = faixas{}
	}
	j, err := json.Marshal([]Faixa(f))
	return string(j), err
}

// Scan lê as faixas do JSON guardado.
func (f *faixas) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, (*[]Faixa)(f))
	case string:
		return json.Unmarshal([]byte(v), (*[]Faixa)(f))
	default:
		return fmt.Errorf("faixas: tipo inesperado %T", src)
	}
}

// textos é uma coluna text[] do Postgres.
type textos []string

// Value grava a lista no formato de array do Postgres: {"Live","Compilation"}.
func (t textos) Value() (driver.Value, error) {
	partes := make([]string, len(t))
	for i, s := range t {
		partes[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	return "{" + strings.Join(partes, ",") + "}", nil
}

// Scan lê o array do Postgres, que chega como texto: {Live,"Audio drama"}.
func (t *textos) Scan(src any) error {
	var bruto string
	switch v := src.(type) {
	case []byte:
		bruto = string(v)
	case string:
		bruto = v
	default:
		return fmt.Errorf("textos: tipo inesperado %T", src)
	}
	if len(bruto) < 2 || bruto[0] != '{' || bruto[len(bruto)-1] != '}' {
		return fmt.Errorf("textos: array mal formado %q", bruto)
	}
	*t = textos{}
	corpo := bruto[1 : len(bruto)-1]
	if corpo == "" {
		return nil
	}
	// Elementos com espaço, vírgula ou aspas vêm entre aspas, com \ escapando o próximo caractere.
	var atual strings.Builder
	entreAspas, escapado := false, false
	for _, r := range corpo {
		switch {
		case escapado:
			atual.WriteRune(r)
			escapado = false
		case r == '\\':
			escapado = true
		case r == '"':
			entreAspas = !entreAspas
		case r == ',' && !entreAspas:
			*t = append(*t, atual.String())
			atual.Reset()
		default:
			atual.WriteRune(r)
		}
	}
	*t = append(*t, atual.String())
	return nil
}
