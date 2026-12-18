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
	esperaDe := novoLimitePorIP(porMinuto)
	return func(c *gin.Context) {
		if espera := esperaDe(c.ClientIP()); espera > 0 {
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
	esperaDe := novoLimitePorIP(porMinuto)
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

// novoLimitePorIP guarda um balde por IP, em memória (só funciona com uma instância da API).
// A função devolvida conta uma request do IP e diz quanto falta esperar; zero é "pode passar".
func novoLimitePorIP(porMinuto int) func(ip string) time.Duration {
	var (
		mu            sync.Mutex
		porIP         = map[string]*limiteIP{}
		ultimaLimpeza = time.Now()
	)

	return func(ip string) time.Duration {
		agora := time.Now()
		mu.Lock()
		defer mu.Unlock()

		// Tira do mapa os IPs parados há mais tempo do que o balde leva para encher de novo,
		// para o mapa não crescer para sempre. Sem goroutine: a limpeza roda numa request.
		if agora.Sub(ultimaLimpeza) > time.Minute {
			for chave, l := range porIP {
				if agora.Sub(l.vistoEm) > time.Minute {
					delete(porIP, chave)
				}
			}
			ultimaLimpeza = agora
		}

		l, ok := porIP[ip]
		if !ok {
			l = &limiteIP{limitador: rate.NewLimiter(rate.Every(time.Minute/time.Duration(porMinuto)), porMinuto)}
			porIP[ip] = l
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

type limiteIP struct {
	limitador *rate.Limiter
	vistoEm   time.Time
}
