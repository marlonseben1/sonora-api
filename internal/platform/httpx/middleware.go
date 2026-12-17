// Package httpx reúne os middlewares e o envelope de erro da API, sem regra de negócio.
package httpx

import (
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	headerRequestID = "X-Request-Id"
	chaveRequestID  = "requestId"
)

// requestIDValido limita o X-Request-Id que vem de fora (ex.: do proxy), para ninguém
// injetar texto arbitrário nos logs.
var requestIDValido = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID reaproveita um X-Request-Id válido que já veio na request ou cria um novo,
// e devolve o mesmo valor na resposta.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(headerRequestID)
		if !requestIDValido.MatchString(id) {
			id = uuid.Must(uuid.NewV7()).String()
		}
		c.Set(chaveRequestID, id)
		c.Header(headerRequestID, id)
		c.Next()
	}
}

// Log registra uma linha por request. Usa o caminho da rota (/v1/escutas/:id), não a
// URL crua, para não gravar parâmetros nem query string com dado pessoal.
func Log(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		inicio := time.Now()
		c.Next()

		rota := c.FullPath()
		if rota == "" {
			rota = "(sem rota)"
		}
		log.LogAttrs(c.Request.Context(), slog.LevelInfo, "request",
			slog.String(chaveRequestID, c.GetString(chaveRequestID)),
			slog.String("metodo", c.Request.Method),
			slog.String("rota", rota),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("duracao", time.Since(inicio)),
		)
	}
}

// Recover transforma um panic em 500 erroInterno. O detalhe vai só para o log.
func Recover(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.ErrorContext(c.Request.Context(), "panic",
					slog.String(chaveRequestID, c.GetString(chaveRequestID)),
					slog.Any("erro", r),
				)
				AbortarComErro(c, http.StatusInternalServerError, ErroInterno)
			}
		}()
		c.Next()
	}
}

// ErroInterno é a resposta para qualquer falha que o cliente não tem como resolver.
var ErroInterno = Erro{
	Codigo:   "erroInterno",
	Mensagem: "Ocorreu um erro ao processar a requisição.",
}
