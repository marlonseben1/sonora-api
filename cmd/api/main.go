// Comando api: sem argumentos sobe o servidor; "migrate" roda as migrações e "health"
// serve de HEALTHCHECK do Docker (a imagem final não tem shell nem curl).
//
//	@title			Sonora API
//	@version		0.1.0
//	@description	API da Sonora, um diário de álbuns.
//	@BasePath		/v1
//
//	@securityDefinitions.apikey	Bearer
//	@in							header
//	@name						Authorization
//	@description				"Bearer " seguido do access token devolvido por /auth/refresh.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pressly/goose/v3"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/marlonseben1/sonora-api/db"
	"github.com/marlonseben1/sonora-api/internal/auth"
	"github.com/marlonseben1/sonora-api/internal/catalogo"
	"github.com/marlonseben1/sonora-api/internal/escutas"
	"github.com/marlonseben1/sonora-api/internal/perfis"
	"github.com/marlonseben1/sonora-api/internal/platform/config"
	"github.com/marlonseben1/sonora-api/internal/platform/coverart"
	"github.com/marlonseben1/sonora-api/internal/platform/database"
	"github.com/marlonseben1/sonora-api/internal/platform/httpx"
	"github.com/marlonseben1/sonora-api/internal/platform/musicbrainz"
	"github.com/marlonseben1/sonora-api/internal/platform/token"
	"github.com/marlonseben1/sonora-api/internal/usuarios"
)

// versaoAPI vai no User-Agent das chamadas ao MusicBrainz e ao Cover Art Archive; acompanha a
// versão da anotação no topo do arquivo.
const versaoAPI = "0.1.0"

const uso = `uso:
  api                        sobe o servidor
  api migrate up|down|status roda as migrações (como sonora_owner)
  api health                 confere se o servidor local responde em /healthz`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return servir()
	}
	switch args[0] {
	case "migrate":
		return migrar(args[1:])
	case "health":
		return checarSaude()
	default:
		return errors.New(uso)
	}
}

func servir() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, nil)
	if cfg.Env == config.EnvDev {
		handler = slog.NewTextHandler(os.Stdout, nil)
	}
	log := slog.New(handler)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	sqlDB, err := conn.DB()
	if err != nil {
		return fmt.Errorf("pegar pool: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	if cfg.Env == config.EnvProd {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	// Nenhum proxy é confiável até o Cloudflare Tunnel entrar; c.ClientIP() usa o IP da conexão.
	if err := r.SetTrustedProxies(nil); err != nil {
		return fmt.Errorf("configurar proxies: %w", err)
	}
	r.Use(httpx.RequestID(), httpx.Log(log), httpx.Recover(log),
		httpx.HeadersSeguranca(cfg.Env == config.EnvProd), httpx.CORS(cfg.SiteURL))

	// Fora do /v1 e do Swagger: quem chama é a infraestrutura, não o site.
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		pingCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := sqlDB.PingContext(pingCtx); err != nil {
			log.WarnContext(c.Request.Context(), "banco não respondeu ao ping",
				slog.String("requestId", c.GetString("requestId")), slog.Any("erro", err))
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	tokens := token.New([]byte(cfg.JWTSecret))
	google := auth.NewGoogle(ctx, cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.APIURL+"/v1/auth/google/retorno")
	if err := os.MkdirAll(cfg.CapasDir, 0o750); err != nil {
		return fmt.Errorf("criar pasta das capas: %w", err)
	}
	catalogoSvc := catalogo.NewService(catalogo.NewRepository(conn), musicbrainz.New(versaoAPI, cfg.MusicBrainzContato),
		coverart.New(versaoAPI, cfg.MusicBrainzContato), cfg.CapasDir)
	escutasSvc := escutas.NewService(escutas.NewRepository(conn), catalogoSvc)
	contas := usuarios.NewService(usuarios.NewRepository(conn), catalogoSvc, escutasSvc)
	authSvc := auth.NewService(auth.NewRepository(conn), google, contas, tokens)

	autenticar := httpx.Autenticar(tokens)
	v1 := r.Group("/v1")
	auth.Rotas(v1, auth.NewHandler(authSvc, log, cfg.APIURL, cfg.SiteURL, []byte(cfg.CookieSecret)),
		autenticar, httpx.ConferirOrigem(cfg.SiteURL))
	usuariosHandler := usuarios.NewHandler(contas, log)
	usuarios.Rotas(v1, usuariosHandler, autenticar)
	exigirCadastro := usuariosHandler.ExigirCadastroCompleto()
	catalogo.Rotas(v1, catalogo.NewHandler(catalogoSvc, log), autenticar, exigirCadastro)
	escutas.Rotas(v1, escutas.NewHandler(escutasSvc, log), autenticar, exigirCadastro)
	perfis.Rotas(v1, perfis.NewHandler(perfis.NewService(contas, escutasSvc), log), autenticar, exigirCadastro)

	// Contrato e UI só em dev: o site lê o openapi.json direto do repo.
	if cfg.Env == config.EnvDev {
		r.StaticFile("/openapi.json", "docs/swagger/openapi.json")
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("/openapi.json")))
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Fila de capas: baixa do Cover Art Archive, uma por vez, as capas dos álbuns copiados.
	go catalogoSvc.ProcessarCapas(ctx, log)

	// Rotina de hora em hora: apaga as contas com a exclusão vencida e as sessões expiradas há
	// mais de 30 dias, e põe de volta na fila as capas pendentes. Uma goroutine basta enquanto
	// houver uma instância da API; roda ao subir e de hora em hora, para a conta sumir no
	// máximo uma hora depois da carência.
	go func() {
		// Desligar a API no meio de uma rodada cancela o DELETE (que volta atrás inteiro): não é
		// erro, a próxima rodada apaga.
		rodada := func() {
			if n, err := contas.ApagarContasVencidas(ctx); err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "apagar contas vencidas", slog.Any("erro", err))
			} else if n > 0 {
				log.InfoContext(ctx, "contas apagadas", slog.Int64("quantidade", n))
			}
			if n, err := authSvc.ApagarSessoesExpiradas(ctx); err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "apagar sessões expiradas", slog.Any("erro", err))
			} else if n > 0 {
				log.InfoContext(ctx, "sessões expiradas apagadas", slog.Int64("quantidade", n))
			}
			if err := catalogoSvc.ReenfileirarCapas(ctx); err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "reenfileirar capas", slog.Any("erro", err))
			}
		}
		rodada()
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				rodada()
			}
		}
	}()

	erroServidor := make(chan error, 1)
	go func() {
		log.Info("servidor no ar", slog.String("porta", cfg.Port), slog.String("env", cfg.Env))
		erroServidor <- srv.ListenAndServe()
	}()

	select {
	case err := <-erroServidor:
		return fmt.Errorf("servidor: %w", err)
	case <-ctx.Done():
	}

	log.Info("desligando")
	desligarCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(desligarCtx); err != nil {
		return fmt.Errorf("desligar servidor: %w", err)
	}
	return nil
}

func migrar(args []string) error {
	if len(args) != 1 {
		return errors.New(uso)
	}

	url, err := config.MigrationsDatabaseURL()
	if err != nil {
		return err
	}

	ctx := context.Background()
	conn, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	sqlDB, err := conn.DB()
	if err != nil {
		return fmt.Errorf("pegar pool: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	arquivos, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("abrir migrações: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, arquivos)
	if errors.Is(err, goose.ErrNoMigrations) {
		fmt.Println("nenhuma migração em db/migrations")
		return nil
	}
	if err != nil {
		return fmt.Errorf("preparar migrações: %w", err)
	}

	switch args[0] {
	case "up":
		resultados, err := provider.Up(ctx)
		for _, r := range resultados {
			fmt.Println("aplicada:", r.Source.Path, r.Duration)
		}
		if err != nil {
			return fmt.Errorf("migrate up: %w", err)
		}
		if len(resultados) == 0 {
			fmt.Println("nada a aplicar")
		}
	case "down":
		r, err := provider.Down(ctx)
		if err != nil {
			return fmt.Errorf("migrate down: %w", err)
		}
		fmt.Println("revertida:", r.Source.Path, r.Duration)
	case "status":
		estados, err := provider.Status(ctx)
		if err != nil {
			return fmt.Errorf("migrate status: %w", err)
		}
		for _, s := range estados {
			fmt.Println(s.State, s.Source.Path)
		}
	default:
		return errors.New(uso)
	}
	return nil
}

func checarSaude() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost:"+cfg.Port+"/healthz", nil)
	if err != nil {
		return fmt.Errorf("health: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("health: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: status %d", resp.StatusCode)
	}
	return nil
}
