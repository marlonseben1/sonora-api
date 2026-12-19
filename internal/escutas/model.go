// Package escutas cuida das escutas: cada vez que a pessoa escutou um álbum, com a nota e o
// comentário daquele momento, e o diário que elas formam.
package escutas

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// formatoData é como a data da escuta vai e volta no JSON: só o dia, sem hora nem fuso.
const formatoData = "2006-01-02"

// Escuta é como o site recebe uma escuta.
type Escuta struct {
	ID           uuid.UUID   `json:"id"`
	Album        AlbumEscuta `json:"album"`
	OuvidaEm     string      `json:"ouvidaEm" format:"date" example:"2026-12-15"`
	Nota         int         `json:"nota" minimum:"1" maximum:"10"` // 1 = ½ estrela, 10 = 5 estrelas
	Comentario   *string     `json:"comentario" extensions:"x-nullable"`
	CriadoEm     time.Time   `json:"criadoEm"`
	AtualizadoEm time.Time   `json:"atualizadoEm"`
} //	@name	Escuta

// AlbumEscuta é o resumo do álbum que acompanha cada escuta.
type AlbumEscuta struct {
	MBID    uuid.UUID `json:"mbid"`
	Titulo  string    `json:"titulo"`
	Credito string    `json:"credito"`
	Ano     *int      `json:"ano" extensions:"x-nullable"`
	CapaURL *string   `json:"capaUrl" extensions:"x-nullable"`
} //	@name	AlbumEscuta

// NovaEscuta é o corpo do registro de uma escuta.
type NovaEscuta struct {
	AlbumMbid  uuid.UUID `json:"albumMbid" swaggertype:"string" format:"uuid"`
	OuvidaEm   *data     `json:"ouvidaEm" swaggertype:"string" format:"date" example:"2026-12-15"`
	Nota       *int      `json:"nota" minimum:"1" maximum:"10"`
	Comentario *string   `json:"comentario" extensions:"x-nullable" validate:"optional"`
} //	@name	NovaEscuta

// AlteracaoEscuta é o corpo da edição: só os campos presentes mudam. comentario null limpa o
// comentário; ouvidaEm e nota não podem ficar vazios.
type AlteracaoEscuta struct {
	OuvidaEm   opcional[data]   `json:"ouvidaEm" swaggertype:"string" format:"date" example:"2026-12-15" validate:"optional"`
	Nota       opcional[int]    `json:"nota" swaggertype:"integer" minimum:"1" maximum:"10" validate:"optional"`
	Comentario opcional[string] `json:"comentario" swaggertype:"string" extensions:"x-nullable" validate:"optional"`
} //	@name	AlteracaoEscuta

// PaginaEscutas é uma página do diário.
type PaginaEscutas struct {
	Itens []Escuta `json:"itens"`
	// Vai no ?cursor= da próxima página; null quando acabou.
	ProximoCursor *string `json:"proximoCursor" extensions:"x-nullable"`
} //	@name	PaginaEscutas

// NoAlbum são as minhas escutas de um álbum, da mais recente para a mais antiga.
type NoAlbum struct {
	// Nota da escuta mais recente; null se ainda não há escuta.
	NotaAtual *int     `json:"notaAtual" extensions:"x-nullable"`
	Escutas   []Escuta `json:"escutas"`
} //	@name	EscutasDoAlbum

// Estatisticas resume as escutas de uma pessoa. Cada escuta conta, inclusive as repetidas do
// mesmo álbum.
type Estatisticas struct {
	TotalEscutas int `json:"totalEscutas"`
	// Média das notas em estrelas, com uma casa (3.5 = três estrelas e meia); null sem escutas.
	Media *float64 `json:"media" extensions:"x-nullable" example:"3.8"`
	// Escutas por nota: a 1ª posição é ½ estrela e a 10ª, 5 estrelas.
	Distribuicao []int `json:"distribuicao"`
} //	@name	Estatisticas

// ContagemNota é quantas escutas de uma pessoa têm uma nota.
type ContagemNota struct {
	Nota       int `gorm:"column:nota"`
	Quantidade int `gorm:"column:quantidade"`
}

var (
	// errEscutaNaoEncontrada vale tanto para a escuta que não existe quanto para a de outra
	// pessoa: a resposta não revela que a escuta existe.
	errEscutaNaoEncontrada = errors.New("escuta não encontrada")
	// ErrCursorInvalido é o cursor de página que não veio de um proximoCursor (adulterado).
	ErrCursorInvalido = errors.New("cursor inválido")
)

// mudanca são as colunas que um PATCH grava; ponteiro nil (ou comentarioMuda false) quer
// dizer "não mexe". comentario nil com comentarioMuda true limpa o comentário.
type mudanca struct {
	ouvidaEm       *time.Time
	nota           *int
	comentarioMuda bool
	comentario     *string
	atualizadoEm   time.Time
}

// linha é a tabela escutas.
type linha struct {
	ID           uuid.UUID `gorm:"column:id"`
	UsuarioID    uuid.UUID `gorm:"column:usuario_id"`
	AlbumID      uuid.UUID `gorm:"column:album_id"`
	OuvidaEm     time.Time `gorm:"column:ouvida_em"`
	Nota         int       `gorm:"column:nota"`
	Comentario   *string   `gorm:"column:comentario"`
	CriadoEm     time.Time `gorm:"column:criado_em"`
	AtualizadoEm time.Time `gorm:"column:atualizado_em"`
}

// TableName diz ao GORM o nome da tabela.
func (linha) TableName() string { return "escutas" }

// Registro é a escuta como está no banco, junto com o resumo do álbum (lido com um JOIN em
// albuns).
type Registro struct {
	ID           uuid.UUID `gorm:"column:id"`
	OuvidaEm     time.Time `gorm:"column:ouvida_em"`
	Nota         int       `gorm:"column:nota"`
	Comentario   *string   `gorm:"column:comentario"`
	CriadoEm     time.Time `gorm:"column:criado_em"`
	AtualizadoEm time.Time `gorm:"column:atualizado_em"`
	AlbumMBID    uuid.UUID `gorm:"column:album_mbid"`
	AlbumTitulo  string    `gorm:"column:album_titulo"`
	AlbumCredito string    `gorm:"column:album_credito"`
	AlbumAno     *int      `gorm:"column:album_ano"`

	AlbumTemCapa    *bool      `gorm:"column:album_tem_capa"`
	AlbumCapaVersao *time.Time `gorm:"column:album_capa_versao"`
}

// data é um dia no formato "2026-12-15", sem hora nem fuso. Data em outro formato faz a
// leitura do corpo falhar com 400.
type data struct{ time.Time }

// UnmarshalJSON lê "AAAA-MM-DD".
func (d *data) UnmarshalJSON(b []byte) error {
	var texto string
	if err := json.Unmarshal(b, &texto); err != nil {
		return err
	}
	t, err := time.Parse(formatoData, texto)
	if err != nil {
		return fmt.Errorf("data fora do formato %s: %w", formatoData, err)
	}
	d.Time = t
	return nil
}

// opcional separa, num PATCH, o campo ausente (não muda) do campo null (limpa).
type opcional[T any] struct {
	definido bool
	valor    *T
}

// UnmarshalJSON só é chamado quando o campo aparece no corpo, inclusive com null.
func (o *opcional[T]) UnmarshalJSON(b []byte) error {
	o.definido = true
	if string(b) == "null" {
		o.valor = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.valor = &v
	return nil
}
