package httpx

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

const codigoLimiteRequisicoes = "limiteRequisicoes"

// LimitarPorIP deixa passar até porMinuto requests por IP e responde 429 com o envelope de
// erro acima disso. Cada chamada cria um limite próprio: rotas que usam o mesmo middleware
// dividem o mesmo limite.
func LimitarPorIP(porMinuto int) gin.HandlerFunc {
	return limitar(porMinuto, time.Minute, func(c *gin.Context) string { return c.ClientIP() })
}

// LimitarPorUsuario é o LimitarPorIP contado por pessoa logada. Vai depois do Autenticar.
func LimitarPorUsuario(porMinuto int) gin.HandlerFunc {
	return limitar(porMinuto, time.Minute, usuarioDe)
}

// LimitarPorUsuarioPorDia é o LimitarPorUsuario para rotas caras e raras (a exportação de
// dados). Como os outros, fica em memória: reiniciar a API zera a contagem.
func LimitarPorUsuarioPorDia(porDia int) gin.HandlerFunc {
	return limitar(porDia, 24*time.Hour, usuarioDe)
}

func usuarioDe(c *gin.Context) string { return AtorDe(c).UsuarioID.String() }

func limitar(quantidade int, periodo time.Duration, chave func(*gin.Context) string) gin.HandlerFunc {
	esperaDe := novoLimitePorChave(quantidade, periodo)
	return func(c *gin.Context) {
		if espera := esperaDe(chave(c)); espera > 0 {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(espera.Seconds()))))
			AbortarComErro(c, http.StatusTooManyRequests, Erro{
				Codigo:   codigoLimiteRequisicoes,
				Mensagem: "Muitas tentativas. Aguarde um pouco e tente de novo.",
			})
			return
		}
		c.Next()
	}
}

// LimitarNavegacaoPorIP é o LimitarPorIP para rotas que o navegador abre como página (o
// login com Google): em vez de um JSON cru na tela, redireciona para destino com
// ?erro=limiteRequisicoes.
func LimitarNavegacaoPorIP(porMinuto int, destino string) gin.HandlerFunc {
	esperaDe := novoLimitePorChave(porMinuto, time.Minute)
	return func(c *gin.Context) {
		if esperaDe(c.ClientIP()) > 0 {
			c.Header("Cache-Control", "no-store")
			c.Redirect(http.StatusFound, destino+"?erro="+codigoLimiteRequisicoes)
			c.Abort()
			return
		}
		c.Next()
	}
}

// novoLimitePorChave guarda um balde por chave (IP ou usuário), em memória (só funciona com
// uma instância da API), com quantidade fichas que voltam ao longo do periodo. A função
// devolvida conta uma request da chave e diz quanto falta esperar; zero é "pode passar".
func novoLimitePorChave(quantidade int, periodo time.Duration) func(chave string) time.Duration {
	var (
		mu            sync.Mutex
		porChave      = map[string]*limite{}
		ultimaLimpeza = time.Now()
	)

	return func(chave string) time.Duration {
		agora := time.Now()
		mu.Lock()
		defer mu.Unlock()

		// Tira do mapa as chaves paradas há mais tempo do que o balde leva para encher de novo,
		// para o mapa não crescer para sempre. Sem goroutine: a limpeza roda numa request.
		if agora.Sub(ultimaLimpeza) > time.Minute {
			for k, l := range porChave {
				if agora.Sub(l.vistoEm) > periodo {
					delete(porChave, k)
				}
			}
			ultimaLimpeza = agora
		}

		l, ok := porChave[chave]
		if !ok {
			l = &limite{limitador: rate.NewLimiter(rate.Every(periodo/time.Duration(quantidade)), quantidade)}
			porChave[chave] = l
		}
		l.vistoEm = agora

		reserva := l.limitador.ReserveN(agora, 1)
		espera := reserva.DelayFrom(agora)
		if espera > 0 {
			// Request recusada não gasta ficha: quem insiste não empurra a espera para frente.
			reserva.CancelAt(agora)
		}
		return espera
	}
}

type limite struct {
	limitador *rate.Limiter
	vistoEm   time.Time
}
