package httpx

import "github.com/gin-gonic/gin"

// Erro é o corpo de toda resposta de erro, sempre dentro de { "erro": ... }.
// Codigo é estável e em camelCase: é por ele (junto com o status HTTP) que o site decide
// o texto e a forma de mostrar o erro.
// Mensagem é só apoio e nunca traz detalhe interno. Campos aparece só em erro de
// validação, com o problema de cada campo do formulário.
type Erro struct {
	Codigo   string            `json:"codigo"`
	Mensagem string            `json:"mensagem"`
	Campos   map[string]string `json:"campos,omitempty"`
} //	@name	Erro

// RespostaErro é o envelope { "erro": ... } de toda resposta de erro.
type RespostaErro struct {
	Erro Erro `json:"erro"`
} //	@name	RespostaErro

// ErroValidacao é a resposta 422 com o código do problema de cada campo.
func ErroValidacao(campos map[string]string) Erro {
	return Erro{Codigo: "validacao", Mensagem: "Confira os campos destacados.", Campos: campos}
}

// AbortarComErro responde com o envelope de erro e interrompe a request: nenhum handler
// ou middleware seguinte roda depois dela.
func AbortarComErro(c *gin.Context, status int, e Erro) {
	c.AbortWithStatusJSON(status, RespostaErro{Erro: e})
}
