package escutas

import (
	"context"
	"encoding/base64"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/catalogo"
	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

const (
	notaMin = 1
	notaMax = 10
	// tamanhoMaxComentario é o limite do comentário, em caracteres (não bytes).
	tamanhoMaxComentario = 500

	limitePadrao = 20
	limiteMax    = 50

	// fusoMaisAdiantado é UTC+14 (Kiribati). A API não sabe o fuso do aparelho, então "hoje" é
	// o hoje mais adiantado do planeta: nenhuma data que já seja hoje em algum lugar é
	// recusada. O site já impede escolher data futura no seletor.
	fusoMaisAdiantado = 14 * time.Hour
)

// dataMin é a data mais antiga aceita para uma escuta; antes disso é erro de digitação.
var dataMin = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)

type repositorio interface {
	Criar(ctx context.Context, e linha) error
	Buscar(ctx context.Context, usuarioID, id uuid.UUID) (Registro, bool, error)
	Atualizar(ctx context.Context, usuarioID, id uuid.UUID, m mudanca) (bool, error)
	Excluir(ctx context.Context, usuarioID, id uuid.UUID) (bool, error)
	Diario(ctx context.Context, usuarioID uuid.UUID, depoisDe *cursor, limite int) ([]Registro, error)
	DoAlbum(ctx context.Context, usuarioID, albumMBID uuid.UUID) ([]Registro, error)
	ContagemPorNota(ctx context.Context, usuarioID uuid.UUID) ([]ContagemNota, error)
	Todas(ctx context.Context, usuarioID uuid.UUID) ([]Registro, error)
}

type copiasDeAlbum interface {
	Garantir(ctx context.Context, mbid string) (catalogo.AlbumCopiado, error)
}

// Service tem as regras das escutas.
type Service struct {
	repo   repositorio
	albuns copiasDeAlbum
	agora  func() time.Time
}

// NewService cria o Service.
func NewService(repo repositorio, albuns copiasDeAlbum) *Service {
	return &Service{repo: repo, albuns: albuns, agora: time.Now}
}

// Registrar grava uma escuta de quem chamou. Se o álbum ainda não tem cópia local, copia
// antes do MusicBrainz.
func (s *Service) Registrar(ctx context.Context, a ator.Ator, n NovaEscuta) (Escuta, error) {
	agora := s.agora()
	erros := validacao.Erros{}
	if n.AlbumMbid == uuid.Nil {
		erros["albumMbid"] = "obrigatorio"
	}
	var ouvidaEm time.Time
	if n.OuvidaEm == nil {
		erros["ouvidaEm"] = "obrigatorio"
	} else {
		ouvidaEm = n.OuvidaEm.Time
		validarData(erros, ouvidaEm, agora)
	}
	if n.Nota == nil {
		erros["nota"] = "obrigatorio"
	} else {
		validarNota(erros, *n.Nota)
	}
	comentario := normalizarComentario(erros, n.Comentario)
	// Valida tudo antes de copiar o álbum, para entrada inválida não gastar chamada ao MusicBrainz.
	if len(erros) > 0 {
		return Escuta{}, erros
	}

	album, err := s.albuns.Garantir(ctx, n.AlbumMbid.String())
	if err != nil {
		return Escuta{}, err
	}

	l := linha{
		ID:           uuid.Must(uuid.NewV7()),
		UsuarioID:    a.UsuarioID,
		AlbumID:      album.ID,
		OuvidaEm:     ouvidaEm,
		Nota:         *n.Nota,
		Comentario:   comentario,
		CriadoEm:     horario(agora),
		AtualizadoEm: horario(agora),
	}
	if err := s.repo.Criar(ctx, l); err != nil {
		return Escuta{}, err
	}
	return escutaDe(Registro{
		ID:           l.ID,
		OuvidaEm:     l.OuvidaEm,
		Nota:         l.Nota,
		Comentario:   l.Comentario,
		CriadoEm:     l.CriadoEm,
		AtualizadoEm: l.AtualizadoEm,
		AlbumMBID:    album.MBID,
		AlbumTitulo:  album.Titulo,
		AlbumCredito: album.Credito,
		AlbumAno:     album.Ano,

		AlbumTemCapa:    album.TemCapa,
		AlbumCapaVersao: album.CapaVersao,
	}), nil
}

// Alterar muda data, nota ou comentário de uma escuta de quem chamou. Só os campos presentes
// no corpo mudam.
func (s *Service) Alterar(ctx context.Context, a ator.Ator, idTexto string, alt AlteracaoEscuta) (Escuta, error) {
	id, err := uuid.Parse(idTexto)
	if err != nil {
		return Escuta{}, errEscutaNaoEncontrada
	}

	agora := s.agora()
	erros := validacao.Erros{}
	m := mudanca{comentarioMuda: alt.Comentario.definido}
	if alt.OuvidaEm.definido {
		if alt.OuvidaEm.valor == nil {
			erros["ouvidaEm"] = "obrigatorio"
		} else {
			m.ouvidaEm = &alt.OuvidaEm.valor.Time
			validarData(erros, *m.ouvidaEm, agora)
		}
	}
	if alt.Nota.definido {
		if alt.Nota.valor == nil {
			erros["nota"] = "obrigatorio"
		} else {
			m.nota = alt.Nota.valor
			validarNota(erros, *m.nota)
		}
	}
	if m.comentarioMuda {
		m.comentario = normalizarComentario(erros, alt.Comentario.valor)
	}
	if len(erros) > 0 {
		return Escuta{}, erros
	}

	// Só as colunas que vieram no corpo são gravadas, sem ler antes: dois PATCH ao mesmo tempo
	// (um na nota, outro no comentário) não desfazem um ao outro.
	if m.ouvidaEm != nil || m.nota != nil || m.comentarioMuda {
		m.atualizadoEm = horario(agora)
		ok, err := s.repo.Atualizar(ctx, a.UsuarioID, id, m)
		if err != nil {
			return Escuta{}, err
		}
		if !ok {
			return Escuta{}, errEscutaNaoEncontrada
		}
	}

	e, ok, err := s.repo.Buscar(ctx, a.UsuarioID, id)
	if err != nil {
		return Escuta{}, err
	}
	if !ok {
		// Excluída por outra request logo depois da gravação.
		return Escuta{}, errEscutaNaoEncontrada
	}
	return escutaDe(e), nil
}

// Excluir apaga uma escuta de quem chamou.
func (s *Service) Excluir(ctx context.Context, a ator.Ator, idTexto string) error {
	id, err := uuid.Parse(idTexto)
	if err != nil {
		return errEscutaNaoEncontrada
	}
	ok, err := s.repo.Excluir(ctx, a.UsuarioID, id)
	if err != nil {
		return err
	}
	if !ok {
		return errEscutaNaoEncontrada
	}
	return nil
}

// Diario lista as escutas de quem chamou, da mais recente para a mais antiga, uma página por
// vez. cursor é o proximoCursor da página anterior (vazio na primeira).
func (s *Service) Diario(ctx context.Context, a ator.Ator, cursorTexto, limiteTexto string) (PaginaEscutas, error) {
	return s.DiarioDe(ctx, a.UsuarioID, cursorTexto, limiteTexto)
}

// DiarioDe é o Diario de qualquer pessoa. Não confere quem pode ver: é para quem já decidiu
// isso, como o perfil (que só mostra contas ativas).
func (s *Service) DiarioDe(ctx context.Context, usuarioID uuid.UUID, cursorTexto, limiteTexto string) (PaginaEscutas, error) {
	limite := limitePadrao
	if limiteTexto != "" {
		n, err := strconv.Atoi(limiteTexto)
		if err != nil || n < 1 || n > limiteMax {
			return PaginaEscutas{}, validacao.Erros{"limite": "foraDoIntervalo"}
		}
		limite = n
	}
	var depoisDe *cursor
	if cursorTexto != "" {
		c, err := lerCursor(cursorTexto)
		if err != nil {
			return PaginaEscutas{}, ErrCursorInvalido
		}
		depoisDe = &c
	}

	// Um a mais que o limite, só para saber se existe próxima página.
	linhas, err := s.repo.Diario(ctx, usuarioID, depoisDe, limite+1)
	if err != nil {
		return PaginaEscutas{}, err
	}
	p := PaginaEscutas{Itens: make([]Escuta, 0, min(len(linhas), limite))}
	if len(linhas) > limite {
		linhas = linhas[:limite]
		ultima := linhas[limite-1]
		proximo := cursor{ouvidaEm: ultima.OuvidaEm, id: ultima.ID}.texto()
		p.ProximoCursor = &proximo
	}
	for _, l := range linhas {
		p.Itens = append(p.Itens, escutaDe(l))
	}
	return p, nil
}

// Recentes são as n escutas mais recentes de uma pessoa, na ordem do diário. Como DiarioDe,
// não confere quem pode ver.
func (s *Service) Recentes(ctx context.Context, usuarioID uuid.UUID, n int) ([]Escuta, error) {
	linhas, err := s.repo.Diario(ctx, usuarioID, nil, n)
	if err != nil {
		return nil, err
	}
	return escutasDe(linhas), nil
}

// TodasDe são todas as escutas de uma pessoa, na ordem do diário, para a exportação dos dados
// dela. Como DiarioDe, não confere quem pode ver.
func (s *Service) TodasDe(ctx context.Context, usuarioID uuid.UUID) ([]Escuta, error) {
	linhas, err := s.repo.Todas(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	return escutasDe(linhas), nil
}

func escutasDe(linhas []Registro) []Escuta {
	escutas := make([]Escuta, 0, len(linhas))
	for _, l := range linhas {
		escutas = append(escutas, escutaDe(l))
	}
	return escutas
}

// Estatisticas conta as escutas de uma pessoa por nota e tira a média. Como DiarioDe, não
// confere quem pode ver.
func (s *Service) Estatisticas(ctx context.Context, usuarioID uuid.UUID) (Estatisticas, error) {
	contagens, err := s.repo.ContagemPorNota(ctx, usuarioID)
	if err != nil {
		return Estatisticas{}, err
	}
	e := Estatisticas{Distribuicao: make([]int, notaMax-notaMin+1)}
	soma := 0
	for _, c := range contagens {
		e.Distribuicao[c.Nota-notaMin] = c.Quantidade
		e.TotalEscutas += c.Quantidade
		soma += c.Nota * c.Quantidade
	}
	if e.TotalEscutas > 0 {
		// A nota vai de 1 a 10 (meias estrelas): a média em estrelas é soma/total/2, e com uma
		// casa é round(soma/total/2*10)/10 = round(soma*5/total)/10. Em inteiros até a divisão
		// final, para 3.85 não virar 3.8 por erro de ponto flutuante.
		media := math.Round(float64(soma*5)/float64(e.TotalEscutas)) / 10
		e.Media = &media
	}
	return e, nil
}

// DoAlbum lista as escutas de quem chamou para um álbum, com a nota atual (a da escuta mais
// recente). Álbum sem escuta, ou ainda sem cópia local, volta com a lista vazia.
func (s *Service) DoAlbum(ctx context.Context, a ator.Ator, mbidTexto string) (NoAlbum, error) {
	mbid, err := uuid.Parse(mbidTexto)
	if err != nil {
		return NoAlbum{}, catalogo.ErrAlbumNaoEncontrado
	}
	linhas, err := s.repo.DoAlbum(ctx, a.UsuarioID, mbid)
	if err != nil {
		return NoAlbum{}, err
	}
	r := NoAlbum{Escutas: make([]Escuta, 0, len(linhas))}
	if len(linhas) > 0 {
		r.NotaAtual = &linhas[0].Nota
	}
	for _, l := range linhas {
		r.Escutas = append(r.Escutas, escutaDe(l))
	}
	return r, nil
}

func validarData(erros validacao.Erros, d, agora time.Time) {
	hojeMaisAdiantado := agora.UTC().Add(fusoMaisAdiantado).Format(formatoData)
	switch {
	case d.Format(formatoData) > hojeMaisAdiantado:
		erros["ouvidaEm"] = "dataNoFuturo"
	case d.Before(dataMin):
		erros["ouvidaEm"] = "foraDoIntervalo"
	}
}

func validarNota(erros validacao.Erros, nota int) {
	if nota < notaMin || nota > notaMax {
		erros["nota"] = "foraDoIntervalo"
	}
}

// normalizarComentario tira os espaços das pontas; comentário vazio vira nenhum comentário.
// Aceita quebra de linha e tab, mas não outros caracteres de controle.
func normalizarComentario(erros validacao.Erros, c *string) *string {
	if c == nil {
		return nil
	}
	texto := strings.TrimSpace(*c)
	switch {
	case texto == "":
		return nil
	case utf8.RuneCountInString(texto) > tamanhoMaxComentario:
		erros["comentario"] = "muitoLongo"
	case strings.ContainsFunc(texto, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}):
		erros["comentario"] = "caractereInvalido"
	}
	return &texto
}

func escutaDe(l Registro) Escuta {
	return Escuta{
		ID: l.ID,
		Album: AlbumEscuta{
			MBID:    l.AlbumMBID,
			Titulo:  l.AlbumTitulo,
			Credito: l.AlbumCredito,
			Ano:     l.AlbumAno,
			CapaURL: catalogo.CapaURL(l.AlbumMBID, l.AlbumTemCapa, l.AlbumCapaVersao),
		},
		OuvidaEm:     l.OuvidaEm.Format(formatoData),
		Nota:         l.Nota,
		Comentario:   l.Comentario,
		CriadoEm:     l.CriadoEm.UTC(),
		AtualizadoEm: l.AtualizadoEm.UTC(),
	}
}

// horario é o instante como o banco guarda: em UTC e com precisão de microssegundos. Assim a
// resposta do POST traz o mesmo valor que um GET da mesma escuta trará depois.
func horario(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

// cursor é a posição da última escuta de uma página do diário: (data, id), a mesma ordem da
// listagem. Para o site ele é opaco: "2026-12-15|<id>" em base64.
type cursor struct {
	ouvidaEm time.Time
	id       uuid.UUID
}

func (c cursor) texto() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.ouvidaEm.Format(formatoData) + "|" + c.id.String()))
}

func lerCursor(texto string) (cursor, error) {
	bruto, err := base64.RawURLEncoding.DecodeString(texto)
	if err != nil {
		return cursor{}, err
	}
	dataTexto, idTexto, ok := strings.Cut(string(bruto), "|")
	if !ok {
		return cursor{}, ErrCursorInvalido
	}
	d, err := time.Parse(formatoData, dataTexto)
	if err != nil {
		return cursor{}, err
	}
	id, err := uuid.Parse(idTexto)
	if err != nil {
		return cursor{}, err
	}
	return cursor{ouvidaEm: d, id: id}, nil
}
