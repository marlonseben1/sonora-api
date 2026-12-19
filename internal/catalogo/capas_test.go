package catalogo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/platform/coverart"
)

// jpeg é o começo de um arquivo JPEG, o bastante para passar por uma imagem nos testes.
func jpeg(marca string) []byte { return append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, marca...) }

type caaFalso struct {
	capas      map[string]coverart.Capa
	erroCapa   error
	imagens    map[string][]byte
	erroBaixar map[string]error
	consultas  int
	baixados   int
}

func novoCAAFalso() *caaFalso {
	return &caaFalso{capas: map[string]coverart.Capa{}, imagens: map[string][]byte{}, erroBaixar: map[string]error{}}
}

// comCapa cadastra a capa do álbum no acervo falso, com as duas imagens.
func (c *caaFalso) comCapa(mbid uuid.UUID, id string) {
	capa := coverart.Capa{ID: id, URL250: "https://caa/" + id + "/250", URL500: "https://caa/" + id + "/500"}
	c.capas[mbid.String()] = capa
	c.imagens[capa.URL250] = jpeg(id + "-250")
	c.imagens[capa.URL500] = jpeg(id + "-500")
}

func (c *caaFalso) Capa(_ context.Context, mbid string) (coverart.Capa, error) {
	c.consultas++
	if c.erroCapa != nil {
		return coverart.Capa{}, c.erroCapa
	}
	capa, ok := c.capas[mbid]
	if !ok {
		return coverart.Capa{}, coverart.ErrSemCapa
	}
	return capa, nil
}

func (c *caaFalso) Baixar(_ context.Context, endereco string) ([]byte, error) {
	c.baixados++
	if err := c.erroBaixar[endereco]; err != nil {
		return nil, err
	}
	return c.imagens[endereco], nil
}

// servicoComCapas devolve o service com o Clube da Esquina já copiado e sem capa verificada.
func servicoComCapas(t *testing.T) (*Service, *repoFalso, *caaFalso) {
	t.Helper()
	repo := novoRepoFalso()
	repo.albuns[clubeMBID] = copiaDoClube(agoraTeste)
	s := novoServiceTeste(t, repo, novoMBFalso())
	caa := novoCAAFalso()
	s.caa = caa
	return s, repo, caa
}

func lerCapa(t *testing.T, s *Service, tamanho string) []byte {
	t.Helper()
	b, err := os.ReadFile(s.arquivoCapa(clubeMBID, tamanho))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCapaURL(t *testing.T) {
	sim, nao := true, false
	versao := time.Unix(1765836600, 0)
	casos := []struct {
		nome    string
		temCapa *bool
		versao  *time.Time
		quer    *string
	}{
		{"guardada", &sim, &versao, ptr("/v1/albuns/" + clubeMBID.String() + "/capa/250?v=1765836600")},
		{"sem capa", &nao, nil, nil},
		{"não verificada", nil, nil, ptr("https://coverartarchive.org/release-group/" + clubeMBID.String() + "/front-250")},
		{"tem capa mas ainda não guardada", &sim, nil, ptr("https://coverartarchive.org/release-group/" + clubeMBID.String() + "/front-250")},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got := CapaURL(clubeMBID, c.temCapa, c.versao)
			if (got == nil) != (c.quer == nil) || (got != nil && *got != *c.quer) {
				t.Fatalf("CapaURL = %v, quer %v", deref(got), deref(c.quer))
			}
		})
	}
}

func ptr(s string) *string { return &s }

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestGuardarCapaBaixaOsDoisTamanhos(t *testing.T) {
	s, repo, caa := servicoComCapas(t)
	caa.comCapa(clubeMBID, "111")

	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	a := repo.albuns[clubeMBID].album
	if a.TemCapa == nil || !*a.TemCapa || *a.CapaID != "111" || !a.CapaVersao.Equal(agoraTeste) {
		t.Fatalf("álbum = %+v", a)
	}
	if !bytes.Equal(lerCapa(t, s, "250"), jpeg("111-250")) || !bytes.Equal(lerCapa(t, s, "500"), jpeg("111-500")) {
		t.Fatal("arquivos com conteúdo errado")
	}
	// Só os dois arquivos definitivos: nenhum temporário sobrando.
	if itens, _ := os.ReadDir(filepath.Join(s.dirCapas, clubeMBID.String())); len(itens) != 2 {
		t.Fatalf("arquivos na pasta = %d, quer 2", len(itens))
	}
}

func TestGuardarCapaMesmoIDNaoBaixaDeNovo(t *testing.T) {
	s, repo, caa := servicoComCapas(t)
	caa.comCapa(clubeMBID, "111")
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	versao := *repo.albuns[clubeMBID].album.CapaVersao
	s.agora = func() time.Time { return agoraTeste.Add(validadeCopia) }

	caa.baixados = 0
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	if caa.baixados != 0 || !repo.albuns[clubeMBID].album.CapaVersao.Equal(versao) {
		t.Fatalf("baixados = %d, versão = %v", caa.baixados, repo.albuns[clubeMBID].album.CapaVersao)
	}

	// Os arquivos sumiram (volume restaurado sem as capas): baixa de novo, mesmo com o id igual.
	if err := os.RemoveAll(filepath.Join(s.dirCapas, clubeMBID.String())); err != nil {
		t.Fatal(err)
	}
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	if caa.baixados != 2 || !bytes.Equal(lerCapa(t, s, "500"), jpeg("111-500")) {
		t.Fatalf("baixados = %d", caa.baixados)
	}
}

func TestGuardarCapaIDMudouBaixaDeNovo(t *testing.T) {
	s, repo, caa := servicoComCapas(t)
	caa.comCapa(clubeMBID, "111")
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}

	caa.comCapa(clubeMBID, "222")
	depois := agoraTeste.Add(validadeCopia)
	s.agora = func() time.Time { return depois }
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	a := repo.albuns[clubeMBID].album
	if *a.CapaID != "222" || !a.CapaVersao.Equal(depois) || !bytes.Equal(lerCapa(t, s, "250"), jpeg("222-250")) {
		t.Fatalf("álbum = %+v", a)
	}
}

func TestGuardarCapaSemCapaNoAcervo(t *testing.T) {
	s, repo, caa := servicoComCapas(t)
	caa.comCapa(clubeMBID, "111")
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}

	// A capa foi tirada do acervo: some do banco e do disco.
	delete(caa.capas, clubeMBID.String())
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	a := repo.albuns[clubeMBID].album
	if a.TemCapa == nil || *a.TemCapa || a.CapaID != nil || a.CapaVersao != nil {
		t.Fatalf("álbum = %+v", a)
	}
	if _, err := os.Stat(filepath.Join(s.dirCapas, clubeMBID.String())); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pasta da capa: %v", err)
	}
}

func TestGuardarCapaFalhaNaoMudaNada(t *testing.T) {
	t.Run("acervo fora", func(t *testing.T) {
		s, repo, caa := servicoComCapas(t)
		caa.erroCapa = errors.New("status 503")
		if err := s.guardarCapa(t.Context(), clubeMBID); err == nil {
			t.Fatal("quer erro")
		}
		if a := repo.albuns[clubeMBID].album; a.TemCapa != nil || a.CapaVersao != nil {
			t.Fatalf("álbum = %+v", a)
		}
	})

	t.Run("falha ao baixar a de 500", func(t *testing.T) {
		s, repo, caa := servicoComCapas(t)
		caa.comCapa(clubeMBID, "111")
		caa.erroBaixar[caa.capas[clubeMBID.String()].URL500] = errors.New("status 502")
		if err := s.guardarCapa(t.Context(), clubeMBID); err == nil {
			t.Fatal("quer erro")
		}
		if a := repo.albuns[clubeMBID].album; a.TemCapa != nil || a.CapaVersao != nil {
			t.Fatalf("álbum = %+v", a)
		}
		// Nenhuma das duas foi gravada.
		if _, err := os.Stat(filepath.Join(s.dirCapas, clubeMBID.String())); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("pasta da capa: %v", err)
		}
	})
}

func TestGuardarCapaAlbumQueTrocouDeMBID(t *testing.T) {
	s, _, caa := servicoComCapas(t)
	if err := s.guardarCapa(t.Context(), uuid.New()); err != nil {
		t.Fatal(err)
	}
	if caa.consultas != 0 {
		t.Fatalf("consultas = %d, quer 0", caa.consultas)
	}
}

func TestAbrirCapa(t *testing.T) {
	s, _, caa := servicoComCapas(t)
	caa.comCapa(clubeMBID, "111")
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}

	f, err := s.AbrirCapa(clubeMBID.String(), "500")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if !bytes.Equal(b, jpeg("111-500")) {
		t.Fatal("conteúdo errado")
	}

	for _, c := range []struct{ nome, mbid, tamanho string }{
		{"tamanho que não existe", clubeMBID.String(), "1200"},
		{"caminho no tamanho", clubeMBID.String(), "../250"},
		{"mbid mal formado", "../../etc", "250"},
		{"álbum sem capa guardada", uuid.NewString(), "250"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			if _, err := s.AbrirCapa(c.mbid, c.tamanho); !errors.Is(err, ErrCapaNaoEncontrada) {
				t.Fatalf("erro = %v", err)
			}
		})
	}
}

func TestEnfileirarCapa(t *testing.T) {
	s, _, _ := servicoComCapas(t)
	s.enfileirarCapa(clubeMBID)
	s.enfileirarCapa(clubeMBID)
	if len(s.filaCapas) != 1 {
		t.Fatalf("fila = %d, quer 1 (sem repetir)", len(s.filaCapas))
	}

	// Fila cheia: o álbum fica de fora sem travar quem chamou.
	for range tamanhoFilaCapas {
		s.enfileirarCapa(uuid.New())
	}
	if len(s.filaCapas) != tamanhoFilaCapas || len(s.naFila) != tamanhoFilaCapas {
		t.Fatalf("fila = %d, naFila = %d", len(s.filaCapas), len(s.naFila))
	}
}

func TestReenfileirarCapas(t *testing.T) {
	s, repo, caa := servicoComCapas(t)
	sim, nao := true, false

	// Clube: capa guardada e no disco, fica de fora.
	caa.comCapa(clubeMBID, "111")
	if err := s.guardarCapa(t.Context(), clubeMBID); err != nil {
		t.Fatal(err)
	}
	pendente, semCapa, semArquivo := uuid.New(), uuid.New(), uuid.New()
	versao := agoraTeste
	repo.albuns[pendente] = &albumFalso{album: Album{MBID: pendente}}
	repo.albuns[semCapa] = &albumFalso{album: Album{MBID: semCapa, TemCapa: &nao}}
	repo.albuns[semArquivo] = &albumFalso{album: Album{MBID: semArquivo, TemCapa: &sim, CapaVersao: &versao}}

	if err := s.ReenfileirarCapas(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.filaCapas) != 2 || !s.naFila[pendente] || !s.naFila[semArquivo] {
		t.Fatalf("na fila = %v", s.naFila)
	}
}

func TestDetalheEnfileiraCapaEMantemAGuardada(t *testing.T) {
	repo, mb := novoRepoFalso(), novoMBFalso()
	s := novoServiceTeste(t, repo, mb)

	// Cópia nova: entra na fila e, até a capa ser verificada, aponta para o acervo.
	d, err := s.Detalhe(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}
	if !s.naFila[clubeMBID] || d.CapaURL == nil || *d.CapaURL != *CapaURL(clubeMBID, nil, nil) {
		t.Fatalf("naFila = %v, capaUrl = %v", s.naFila, deref(d.CapaURL))
	}

	// Com a capa guardada, a sincronização da cópia velha mantém a capa na resposta.
	if err := repo.GuardarCapa(t.Context(), clubeMBID, "111", agoraTeste); err != nil {
		t.Fatal(err)
	}
	<-s.filaCapas
	delete(s.naFila, clubeMBID)
	s.agora = func() time.Time { return agoraTeste.Add(validadeCopia + time.Hour) }
	d, err = s.Detalhe(t.Context(), clubeMBID.String())
	if err != nil {
		t.Fatal(err)
	}
	if repo.salvos != 2 || !s.naFila[clubeMBID] || *d.CapaURL != *CapaURL(clubeMBID, nil, &agoraTeste) {
		t.Fatalf("salvos = %d, naFila = %v, capaUrl = %v", repo.salvos, s.naFila, deref(d.CapaURL))
	}
}

func TestDetalheMescladoApagaCapaDoMBIDAntigo(t *testing.T) {
	antigo := uuid.MustParse("c0000000-0000-4000-8000-00000000a1d0")
	repo, mb := novoRepoFalso(), novoMBFalso()
	mb.releaseGroups[antigo.String()] = clubeDaEsquina()
	copia := copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))
	copia.album.MBID = antigo
	repo.albuns[antigo] = copia
	s := novoServiceTeste(t, repo, mb)
	pastaAntiga := filepath.Join(s.dirCapas, antigo.String())
	if err := os.MkdirAll(pastaAntiga, 0o750); err != nil {
		t.Fatal(err)
	}

	d, err := s.Detalhe(t.Context(), antigo.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pastaAntiga); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pasta antiga: %v", err)
	}
	if !s.naFila[clubeMBID] || *d.CapaURL != *CapaURL(clubeMBID, nil, nil) {
		t.Fatalf("naFila = %v, capaUrl = %v", s.naFila, deref(d.CapaURL))
	}
}

func TestDetalheMescladoSemTrocaMantemCapaDoMBIDAntigo(t *testing.T) {
	// Outra request já copiou o mbid novo: a linha antiga fica, com a capa dela no disco.
	antigo := uuid.MustParse("c0000000-0000-4000-8000-00000000a1d0")
	repo, mb := novoRepoFalso(), novoMBFalso()
	mb.releaseGroups[antigo.String()] = clubeDaEsquina()
	copia := copiaDoClube(agoraTeste.Add(-validadeCopia - time.Hour))
	copia.album.MBID = antigo
	repo.albuns[antigo] = copia
	s := novoServiceTeste(t, repo, mb)
	pastaAntiga := filepath.Join(s.dirCapas, antigo.String())
	if err := os.MkdirAll(pastaAntiga, 0o750); err != nil {
		t.Fatal(err)
	}
	// Simula a corrida: a cópia do mbid novo aparece entre a busca e a troca.
	repo.antesDaTroca = func() { repo.albuns[clubeMBID] = copiaDoClube(agoraTeste) }

	if _, err := s.Detalhe(t.Context(), antigo.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pastaAntiga); err != nil {
		t.Fatalf("pasta antiga: %v", err)
	}
}
