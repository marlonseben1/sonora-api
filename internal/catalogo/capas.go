package catalogo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/coverart"
)

// tamanhoFilaCapas é quantos álbuns cabem na fila de capas. Com a fila cheia, o álbum fica de
// fora e a rotina de hora em hora põe de novo os que continuam sem capa verificada.
const tamanhoFilaCapas = 1000

// tamanhosCapa são os tamanhos guardados, em px; cada um vira um arquivo <tamanho>.jpg.
var tamanhosCapa = []string{"250", "500"}

type acervoDeCapas interface {
	Capa(ctx context.Context, releaseGroupMBID string) (coverart.Capa, error)
	Baixar(ctx context.Context, endereco string) ([]byte, error)
}

// CapaURL é o endereço da capa que o site usa. Com a capa guardada, aponta para a rota da API
// (o ?v= muda quando a imagem muda, e o navegador pode guardar a imagem para sempre); sem capa
// no acervo, é nil e o site mostra o placeholder; não verificada ainda (ou álbum sem cópia,
// como na busca), aponta direto para o Cover Art Archive.
func CapaURL(mbid uuid.UUID, temCapa *bool, capaVersao *time.Time) *string {
	var u string
	switch {
	case capaVersao != nil:
		u = fmt.Sprintf("/v1/albuns/%s/capa/250?v=%d", mbid, capaVersao.Unix())
	case temCapa != nil && !*temCapa:
		return nil
	default:
		u = "https://coverartarchive.org/release-group/" + mbid.String() + "/front-250"
	}
	return &u
}

// AbrirCapa abre o arquivo da capa guardada do álbum no tamanho pedido ("250" ou "500"). Quem
// chama fecha o arquivo.
func (s *Service) AbrirCapa(mbidTexto, tamanho string) (*os.File, error) {
	mbid, err := uuid.Parse(mbidTexto)
	if err != nil {
		return nil, ErrCapaNaoEncontrada
	}
	if !slices.Contains(tamanhosCapa, tamanho) {
		return nil, ErrCapaNaoEncontrada
	}
	// O caminho é montado com o mbid já validado e na forma canônica, nunca com o texto da URL.
	f, err := os.Open(s.arquivoCapa(mbid, tamanho))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrCapaNaoEncontrada
	}
	if err != nil {
		return nil, fmt.Errorf("abrir capa: %w", err)
	}
	return f, nil
}

// ProcessarCapas atende a fila de capas, um álbum por vez, até o ctx acabar. Roda numa
// goroutine só, criada no boot: assim o Cover Art Archive recebe no máximo uma chamada por vez.
func (s *Service) ProcessarCapas(ctx context.Context, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case mbid := <-s.filaCapas:
			s.mu.Lock()
			delete(s.naFila, mbid)
			s.mu.Unlock()
			// Falhou: a capa fica como estava. Se ainda não tinha sido verificada, a rotina de
			// hora em hora tenta de novo.
			if err := s.guardarCapa(ctx, mbid); err != nil && ctx.Err() == nil {
				log.WarnContext(ctx, "guardar capa", slog.String("mbid", mbid.String()), slog.Any("erro", err))
			}
		}
	}
}

// ReenfileirarCapas põe na fila os álbuns com a capa ainda não verificada (o download falhou
// ou o álbum foi copiado antes das capas serem guardadas) e os que têm capa guardada mas
// perderam os arquivos (o volume das capas fica fora do backup).
func (s *Service) ReenfileirarCapas(ctx context.Context) error {
	albuns, err := s.repo.AlbunsParaCapa(ctx)
	if err != nil {
		return err
	}
	for _, a := range albuns {
		if a.CapaVersao == nil || !s.capaNoDisco(a.MBID) {
			s.enfileirarCapa(a.MBID)
		}
	}
	return nil
}

// enfileirarCapa põe o álbum na fila sem esperar: se ele já está lá ou a fila está cheia,
// não faz nada.
func (s *Service) enfileirarCapa(mbid uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.naFila[mbid] {
		return
	}
	select {
	case s.filaCapas <- mbid:
		s.naFila[mbid] = true
	default:
	}
}

// guardarCapa confere a capa do álbum no Cover Art Archive e deixa o disco e o banco iguais a
// ela. Só baixa as imagens se o id mudou ou se os arquivos sumiram.
func (s *Service) guardarCapa(ctx context.Context, mbid uuid.UUID) error {
	a, _, ok, err := s.repo.BuscarPorMBID(ctx, mbid)
	if err != nil {
		return err
	}
	if !ok {
		// O mbid foi trocado depois de entrar na fila; o novo entra por conta própria.
		return nil
	}

	capa, err := s.caa.Capa(ctx, mbid.String())
	if errors.Is(err, coverart.ErrSemCapa) {
		if a.TemCapa != nil && !*a.TemCapa {
			return nil
		}
		if err := s.repo.MarcarSemCapa(ctx, mbid); err != nil {
			return err
		}
		if err := os.RemoveAll(filepath.Join(s.dirCapas, mbid.String())); err != nil {
			return fmt.Errorf("apagar capa: %w", err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if a.CapaVersao != nil && a.CapaID != nil && *a.CapaID == capa.ID && s.capaNoDisco(mbid) {
		return nil
	}

	// Baixa as duas antes de gravar qualquer uma, para uma falha no meio não deixar os
	// tamanhos com imagens diferentes.
	imagens := map[string][]byte{}
	for tamanho, endereco := range map[string]string{"250": capa.URL250, "500": capa.URL500} {
		if imagens[tamanho], err = s.caa.Baixar(ctx, endereco); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(s.dirCapas, mbid.String()), 0o750); err != nil {
		return fmt.Errorf("criar pasta da capa: %w", err)
	}
	for _, tamanho := range tamanhosCapa {
		if err := gravarAtomico(s.arquivoCapa(mbid, tamanho), imagens[tamanho]); err != nil {
			return err
		}
	}
	return s.repo.GuardarCapa(ctx, mbid, capa.ID, s.agora())
}

func (s *Service) arquivoCapa(mbid uuid.UUID, tamanho string) string {
	return filepath.Join(s.dirCapas, mbid.String(), tamanho+".jpg")
}

func (s *Service) capaNoDisco(mbid uuid.UUID) bool {
	for _, t := range tamanhosCapa {
		if _, err := os.Stat(s.arquivoCapa(mbid, t)); err != nil {
			return false
		}
	}
	return true
}

// gravarAtomico escreve num arquivo temporário da mesma pasta e troca pelo definitivo: quem
// está lendo a capa naquele instante recebe a imagem velha inteira ou a nova inteira.
func gravarAtomico(caminho string, conteudo []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(caminho), ".capa-*")
	if err != nil {
		return fmt.Errorf("gravar capa: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // depois do Rename não existe mais
	if _, err := tmp.Write(conteudo); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("gravar capa: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("gravar capa: %w", err)
	}
	if err := os.Rename(tmp.Name(), caminho); err != nil {
		return fmt.Errorf("gravar capa: %w", err)
	}
	return nil
}
