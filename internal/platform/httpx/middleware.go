// Package httpx reúne os middlewares e o envelope de erro da API, sem regra de negócio.
package httpx

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"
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

// HeadersSeguranca põe em toda resposta o nosniff, para o navegador nunca tratar a resposta
// como outro tipo além do Content-Type (um JSON lido como HTML, por exemplo). Nada do /v1 fica
// em cache (nem no navegador, nem num proxy no caminho), porque quase tudo é dado da pessoa
// logada; quem pode ser guardado, como a capa, troca o Cache-Control no handler. Fica aqui, e
// não no grupo /v1, para valer também no preflight do CORS e nos 404 de rota que não existe.
// Com hsts, manda o HSTS de um ano: o navegador passa a usar só https com a API. Fica de fora
// em dev, onde a API roda em http://localhost e o HSTS prenderia o navegador no https.
func HeadersSeguranca(hsts bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(c.Request.URL.Path, "/v1/") {
			c.Header("Cache-Control", "no-store")
		}
		if hsts {
			c.Header("Strict-Transport-Security", "max-age=31536000")
		}
		c.Next()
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
