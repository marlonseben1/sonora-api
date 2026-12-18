package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// tamanhoMaxCorpo é o maior corpo de request aceito. Nenhuma rota precisa de mais; o limite
// impede que alguém prenda memória do servidor mandando um corpo gigante.
const tamanhoMaxCorpo = 64 << 10 // 64 KB

var erroRequisicaoInvalida = Erro{
	Codigo:   "requisicaoInvalida",
	Mensagem: "Não foi possível ler a requisição.",
}

// LerJSON lê o corpo da request em destino. Recusa com 400 requisicaoInvalida (e devolve
// false) o corpo acima de 64 KB, o JSON malformado ou com tipo errado, o campo que destino
// não conhece e qualquer coisa depois do objeto. Recusar campo desconhecido evita que o
// cliente ache que mandou algo que a API ignorou em silêncio (como um usuarioId).
func LerJSON(c *gin.Context, destino any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, tamanhoMaxCorpo))
	d.DisallowUnknownFields()
	if err := d.Decode(destino); err != nil {
		AbortarComErro(c, http.StatusBadRequest, erroRequisicaoInvalida)
		return false
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		AbortarComErro(c, http.StatusBadRequest, erroRequisicaoInvalida)
		return false
	}
	return true
}
