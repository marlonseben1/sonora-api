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

// LimitarPorIP deixa passar até porMinuto requests por IP, em memória (só funciona com uma
// instância da API). Cada chamada cria um limite próprio: rotas que usam o mesmo
// middleware dividem o mesmo limite.
func LimitarPorIP(porMinuto int) gin.HandlerFunc {
	var (
		mu            sync.Mutex
		porIP         = map[string]*limiteIP{}
		ultimaLimpeza = time.Now()
	)

	return func(c *gin.Context) {
		agora := time.Now()

		mu.Lock()
		// Tira do mapa os IPs parados há mais tempo do que o balde leva para encher de novo,
		// para o mapa não crescer para sempre. Sem goroutine: a limpeza roda numa request.
		if agora.Sub(ultimaLimpeza) > time.Minute {
			for ip, l := range porIP {
				if agora.Sub(l.vistoEm) > time.Minute {
					delete(porIP, ip)
				}
			}
			ultimaLimpeza = agora
		}
		l, ok := porIP[c.ClientIP()]
		if !ok {
			l = &limiteIP{limitador: rate.NewLimiter(rate.Every(time.Minute/time.Duration(porMinuto)), porMinuto)}
			porIP[c.ClientIP()] = l
		}
		l.vistoEm = agora
		reserva := l.limitador.ReserveN(agora, 1)
		espera := reserva.DelayFrom(agora)
		if espera > 0 {
			reserva.CancelAt(agora)
		}
		mu.Unlock()

		if espera > 0 {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(espera.Seconds()))))
			AbortarComErro(c, http.StatusTooManyRequests, Erro{
				Codigo:   "limiteRequisicoes",
				Mensagem: "Muitas tentativas. Aguarde um pouco e tente de novo.",
			})
			return
		}
		c.Next()
	}
}

type limiteIP struct {
	limitador *rate.Limiter
	vistoEm   time.Time
}
