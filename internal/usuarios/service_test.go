package usuarios

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/catalogo"
	"github.com/marlonseben1/sonora-api/internal/escutas"
	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

type repoFalso struct {
	usuarios    map[uuid.UUID]*Usuario
	identidades []*Identidade
	aceites     []AceiteTermo
	// alteracoes conta as chamadas a AlterarConta.
	alteracoes int
	// antesDeAlterar simula outra request gravando entre a leitura e a gravação desta.
	antesDeAlterar func()
	// criarFalhaUmaVez simula outra request criando a mesma conta antes desta.
	criarFalhaUmaVez *Usuario
	// favoritos guarda o ID dos álbuns do top 4 de cada pessoa, em ordem.
	favoritos map[uuid.UUID][]uuid.UUID
	// gravacoesFavoritos conta as chamadas a SubstituirFavoritos.
	gravacoesFavoritos int
	// sessoesRevogadas guarda de quem o AgendarExclusao derrubou as sessões.
	sessoesRevogadas []uuid.UUID
	// sessoes é o que o Sessoes devolve para cada conta.
	sessoes map[uuid.UUID][]SessaoExportada
}

func novoRepoFalso() *repoFalso {
	return &repoFalso{usuarios: map[uuid.UUID]*Usuario{}, favoritos: map[uuid.UUID][]uuid.UUID{}}
}

func (r *repoFalso) Favoritos(_ context.Context, usuarioID uuid.UUID) ([]AlbumDoTop, error) {
	var lista []AlbumDoTop
	for _, id := range r.favoritos[usuarioID] {
		for _, a := range catalogoTeste {
			if a.ID == id {
				lista = append(lista, AlbumDoTop{MBID: a.MBID, Titulo: a.Titulo, Credito: a.Credito, Ano: a.Ano})
			}
		}
	}
	return lista, nil
}

func (r *repoFalso) SubstituirFavoritos(_ context.Context, usuarioID uuid.UUID, albumIDs []uuid.UUID) error {
	r.gravacoesFavoritos++
	if _, ok := r.usuarios[usuarioID]; !ok {
		return errUsuarioNaoEncontrado
	}
	r.favoritos[usuarioID] = albumIDs
	return nil
}

func (r *repoFalso) Identidades(_ context.Context, usuarioID uuid.UUID) ([]Identidade, error) {
	var lista []Identidade
	for _, idt := range r.identidades {
		if idt.UsuarioID == usuarioID {
			lista = append(lista, *idt)
		}
	}
	return lista, nil
}

func (r *repoFalso) Sessoes(_ context.Context, usuarioID uuid.UUID) ([]SessaoExportada, error) {
	return r.sessoes[usuarioID], nil
}

func (r *repoFalso) AgendarExclusao(_ context.Context, usuarioID uuid.UUID, apagarEm, _ time.Time) error {
	u, ok := r.usuarios[usuarioID]
	if !ok || u.ExclusaoAgendadaEm != nil {
		return errUsuarioNaoEncontrado
	}
	u.ExclusaoAgendadaEm = &apagarEm
	r.sessoesRevogadas = append(r.sessoesRevogadas, usuarioID)
	return nil
}

func (r *repoFalso) ApagarContasVencidas(_ context.Context, agora time.Time) (int64, error) {
	var n int64
	for id, u := range r.usuarios {
		if u.ExclusaoAgendadaEm != nil && !u.ExclusaoAgendadaEm.After(agora) {
			delete(r.usuarios, id)
			delete(r.favoritos, id)
			n++
		}
	}
	return n, nil
}

// escutasFalsas devolve uma escuta por conta, com o id da conta como id da escuta, para o teste
// ver de quem são.
type escutasFalsas struct{}

func (escutasFalsas) TodasDe(_ context.Context, usuarioID uuid.UUID) ([]escutas.Escuta, error) {
	return []escutas.Escuta{{ID: usuarioID, Nota: 9, OuvidaEm: "2026-12-15"}}, nil
}

// albunsFalsos faz o papel do catálogo: só conhece os álbuns de catalogoTeste.
type albunsFalsos struct {
	erro     error
	chamadas int
	// mesclados aponta um MBID antigo para o novo, como o MusicBrainz faz ao mesclar álbuns.
	mesclados map[string]string
}

func (f *albunsFalsos) Garantir(_ context.Context, mbid string) (catalogo.AlbumCopiado, error) {
	f.chamadas++
	if f.erro != nil {
		return catalogo.AlbumCopiado{}, f.erro
	}
	if novo, ok := f.mesclados[mbid]; ok {
		mbid = novo
	}
	for _, a := range catalogoTeste {
		if a.MBID.String() == mbid {
			return a, nil
		}
	}
	return catalogo.AlbumCopiado{}, catalogo.ErrAlbumNaoEncontrado
}

var catalogoTeste = func() []catalogo.AlbumCopiado {
	titulos := []string{"Clube da Esquina", "Abbey Road", "Construção", "Acabou Chorare", "Tropicália"}
	lista := make([]catalogo.AlbumCopiado, 0, len(titulos))
	for i, t := range titulos {
		lista = append(lista, catalogo.AlbumCopiado{
			ID: uuid.Must(uuid.NewV7()), MBID: uuid.Must(uuid.NewV7()), Titulo: t, Credito: "Artista", Ano: ptr(1970 + i),
		})
	}
	return lista
}()

func mbids(indices ...int) []uuid.UUID {
	lista := make([]uuid.UUID, 0, len(indices))
	for _, i := range indices {
		lista = append(lista, catalogoTeste[i].MBID)
	}
	return lista
}

func (r *repoFalso) BuscarPorIdentidade(_ context.Context, provedor, sub string) (Usuario, Identidade, bool, error) {
	for _, idt := range r.identidades {
		if idt.Provedor == provedor && idt.Sub == sub {
			return *r.usuarios[idt.UsuarioID], *idt, true, nil
		}
	}
	return Usuario{}, Identidade{}, false, nil
}

func (r *repoFalso) RegistrarLogin(_ context.Context, usuarioID, identidadeID uuid.UUID, email string, _ time.Time) error {
	r.usuarios[usuarioID].Email = email
	r.usuarios[usuarioID].ExclusaoAgendadaEm = nil
	for _, idt := range r.identidades {
		if idt.ID == identidadeID {
			idt.Email = email
		}
	}
	return nil
}

func (r *repoFalso) BuscarPorID(_ context.Context, id uuid.UUID) (Usuario, bool, error) {
	u, ok := r.usuarios[id]
	if !ok || u.ExclusaoAgendadaEm != nil {
		return Usuario{}, false, nil
	}
	return *u, true, nil
}

func (r *repoFalso) BuscarPorNomeUsuario(_ context.Context, nome string) (Usuario, bool, error) {
	for _, u := range r.usuarios {
		if u.NomeUsuario != nil && *u.NomeUsuario == nome {
			return *u, true, nil
		}
	}
	return Usuario{}, false, nil
}

func (r *repoFalso) Aceites(_ context.Context, usuarioID uuid.UUID) ([]AceiteTermo, error) {
	var lista []AceiteTermo
	for _, ac := range r.aceites {
		if ac.UsuarioID == usuarioID {
			lista = append(lista, ac)
		}
	}
	return lista, nil
}

func (r *repoFalso) NomeUsuarioEmUso(_ context.Context, nome string) (bool, error) {
	for _, u := range r.usuarios {
		if u.NomeUsuario != nil && *u.NomeUsuario == nome {
			return true, nil
		}
	}
	return false, nil
}

func (r *repoFalso) ConcluirPrimeiroAcesso(ctx context.Context, usuarioID uuid.UUID, nomeUsuario, nomeExibicao string, aceites []AceiteTermo, agora time.Time) error {
	u, ok := r.usuarios[usuarioID]
	if !ok {
		return errUsuarioNaoEncontrado
	}
	if u.NomeUsuario != nil {
		return errPrimeiroAcessoJaConcluido
	}
	if emUso, _ := r.NomeUsuarioEmUso(ctx, nomeUsuario); emUso {
		return errNomeUsuarioEmUso
	}
	u.NomeUsuario, u.NomeUsuarioDefinidoEm, u.NomeExibicao = &nomeUsuario, &agora, nomeExibicao
	return r.RegistrarAceites(ctx, aceites)
}

func (r *repoFalso) AlterarConta(ctx context.Context, usuarioID uuid.UUID, m mudancaConta, agora time.Time) error {
	r.alteracoes++
	if r.antesDeAlterar != nil {
		r.antesDeAlterar()
	}
	u, ok := r.usuarios[usuarioID]
	if !ok {
		return errUsuarioNaoEncontrado
	}
	if m.nomeUsuario != nil {
		if u.NomeUsuarioDefinidoEm.After(agora.Add(-intervaloTrocaNomeUsuario)) {
			return errTrocaNomeUsuarioCedo
		}
		if emUso, _ := r.NomeUsuarioEmUso(ctx, *m.nomeUsuario); emUso {
			return errNomeUsuarioEmUso
		}
		u.NomeUsuario, u.NomeUsuarioDefinidoEm = m.nomeUsuario, &agora
	}
	if m.nomeExibicao != nil {
		u.NomeExibicao = *m.nomeExibicao
	}
	if m.bio != nil {
		u.Bio = *m.bio
	}
	return nil
}

func (r *repoFalso) RegistrarAceites(_ context.Context, aceites []AceiteTermo) error {
	for _, novo := range aceites {
		if _, ok := r.usuarios[novo.UsuarioID]; !ok {
			return errUsuarioNaoEncontrado
		}
		repetido := false
		for _, ac := range r.aceites {
			if ac.UsuarioID == novo.UsuarioID && ac.Documento == novo.Documento && ac.Versao == novo.Versao {
				repetido = true
			}
		}
		if !repetido {
			r.aceites = append(r.aceites, novo)
		}
	}
	return nil
}

func (r *repoFalso) Criar(_ context.Context, u Usuario, idt Identidade) error {
	if outro := r.criarFalhaUmaVez; outro != nil {
		// A conta da outra request entra primeiro; a desta bate no UNIQUE (provedor, sub).
		r.criarFalhaUmaVez = nil
		r.usuarios[outro.ID] = outro
		r.identidades = append(r.identidades, &Identidade{ID: uuid.Must(uuid.NewV7()), UsuarioID: outro.ID, Provedor: idt.Provedor, Sub: idt.Sub})
		return errIdentidadeJaExiste
	}
	r.usuarios[u.ID] = &u
	r.identidades = append(r.identidades, &idt)
	return nil
}

func TestEntrarComGoogleCriaContaComNomeDoGoogle(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})

	u, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@x.com", Nome: "Ana Souza"})
	if err != nil {
		t.Fatalf("EntrarComGoogle: %v", err)
	}

	if u.NomeExibicao != "Ana Souza" {
		t.Errorf("nome de exibição %q, esperava %q", u.NomeExibicao, "Ana Souza")
	}
	if !u.PrimeiroAcessoPendente() {
		t.Error("conta nova deveria ter primeiro acesso pendente")
	}
	if len(repo.usuarios) != 1 || len(repo.identidades) != 1 {
		t.Errorf("esperava 1 usuário e 1 identidade, vieram %d e %d", len(repo.usuarios), len(repo.identidades))
	}
}

func TestNomeExibicaoInicial(t *testing.T) {
	casos := []struct {
		nome, email, want string
	}{
		{"Ana Souza", "ana@x.com", "Ana Souza"},
		{"   ", "ana.souza@x.com", "ana.souza"},
		{"", "ana@x.com", "ana"},
		// Corta em 30 caracteres, não em 30 bytes: "ç" e "ã" ocupam 2 bytes cada.
		{"Conceição Aparecida da Conceição Silva", "c@x.com", "Conceição Aparecida da Conceiç"},
	}
	for _, c := range casos {
		if got := nomeExibicaoInicial(c.nome, c.email); got != c.want {
			t.Errorf("nomeExibicaoInicial(%q, %q) = %q, esperava %q", c.nome, c.email, got, c.want)
		}
	}
}

func TestEntrarComGoogleNumaContaExistenteCancelaAExclusao(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	primeira, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@x.com", Nome: "Ana"})
	if err != nil {
		t.Fatalf("primeiro login: %v", err)
	}
	agendada := time.Now()
	repo.usuarios[primeira.ID].ExclusaoAgendadaEm = &agendada

	u, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@novo.com", Nome: "Ana"})
	if err != nil {
		t.Fatalf("segundo login: %v", err)
	}

	if u.ID != primeira.ID || len(repo.usuarios) != 1 {
		t.Error("criou outra conta para a mesma identidade")
	}
	if u.ExclusaoAgendadaEm != nil || repo.usuarios[u.ID].ExclusaoAgendadaEm != nil {
		t.Error("a exclusão agendada não foi cancelada")
	}
	if repo.usuarios[u.ID].Email != "ana@novo.com" || u.Email != "ana@novo.com" {
		t.Errorf("e-mail da conta %q, esperava o do último login", repo.usuarios[u.ID].Email)
	}
	if repo.identidades[0].Email != "ana@novo.com" {
		t.Errorf("e-mail da identidade %q, esperava o do último login", repo.identidades[0].Email)
	}
}

func TestEntrarComGoogleAoMesmoTempoUsaAContaCriadaPelaOutraRequest(t *testing.T) {
	repo := novoRepoFalso()
	outra := &Usuario{ID: uuid.Must(uuid.NewV7()), NomeExibicao: "Ana"}
	repo.criarFalhaUmaVez = outra
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})

	u, err := svc.EntrarComGoogle(context.Background(), ContaGoogle{Sub: "1", Email: "ana@x.com", Nome: "Ana"})
	if err != nil {
		t.Fatalf("EntrarComGoogle: %v", err)
	}

	if u.ID != outra.ID || len(repo.usuarios) != 1 {
		t.Error("deveria seguir com a conta criada pela outra request")
	}
}

// contaPendente cria no repositório falso uma conta recém-criada pelo login, ainda sem
// primeiro acesso.
func contaPendente(repo *repoFalso, nomeGoogle, email string) ator.Ator {
	u := &Usuario{ID: uuid.Must(uuid.NewV7()), Email: email, NomeExibicao: nomeGoogle}
	repo.usuarios[u.ID] = u
	return ator.Ator{UsuarioID: u.ID}
}

func contaComNome(repo *repoFalso, nomeUsuario string) {
	u := &Usuario{ID: uuid.Must(uuid.NewV7()), NomeUsuario: &nomeUsuario}
	repo.usuarios[u.ID] = u
}

func primeiroAcessoValido() PrimeiroAcesso {
	return PrimeiroAcesso{
		NomeUsuario:        "ana.souza",
		NomeExibicao:       "Ana Souza",
		Aceites:            append([]Aceite(nil), versoesVigentes...),
		DeclaroIdadeMinima: true,
	}
}

func TestCandidatosNomeUsuario(t *testing.T) {
	casos := []struct {
		nome, email string
		primeiros   []string
	}{
		{"Ana Souza", "a@x.com", []string{"anasouza", "ana.souza"}},
		{"Conceição Álvares", "c@x.com", []string{"conceicaoalvares", "conceicao.alvares"}},
		{"Ana", "a@x.com", []string{"ana"}},
		{"", "Ana.Souza+filtro@gmail.com", []string{"ana.souzafiltro"}},
		// O número no começo sai (o nome abre com letra), e "ana" não se repete como pontuado.
		{"123 Ana", "a@x.com", []string{"ana"}},
		// Corta em 20 e tira o ponto que sobraria solto no fim.
		{"Maria Aparecida dos Santos Oliveira", "m@x.com", []string{"mariaaparecidadossan", "maria.aparecida.dos"}},
	}
	for _, c := range casos {
		got := candidatosNomeUsuario(c.nome, c.email)
		for i, want := range c.primeiros {
			if i >= len(got) || got[i] != want {
				t.Errorf("candidatosNomeUsuario(%q, %q) = %v, esperava começar com %v", c.nome, c.email, got, c.primeiros)
				break
			}
		}
		for _, candidato := range got {
			if problemaNomeUsuario(candidato) == "invalido" {
				t.Errorf("candidato %q (de %q) fora do formato", candidato, c.nome)
			}
		}
	}
}

func TestCandidatosNomeUsuarioTerminamComDoisDigitos(t *testing.T) {
	got := candidatosNomeUsuario("Ana Souza", "a@x.com")
	comDigitos := regexp.MustCompile(`^anasouza[0-9]{2}$`)
	if len(got) != 5 {
		t.Fatalf("esperava 5 candidatos, vieram %v", got)
	}
	for _, candidato := range got[2:] {
		if !comDigitos.MatchString(candidato) {
			t.Errorf("candidato %q deveria ser anasouza + 2 dígitos", candidato)
		}
	}
}

func TestCandidatosNomeUsuarioCompletaNomeCurto(t *testing.T) {
	got := candidatosNomeUsuario("Al", "a@x.com")
	if len(got) == 0 || !regexp.MustCompile(`^al[0-9]$`).MatchString(got[0]) {
		t.Fatalf("candidatos %v, esperava começar com al + 1 dígito", got)
	}
	for _, candidato := range got {
		if problemaNomeUsuario(candidato) != "" {
			t.Errorf("candidato %q deveria ser válido", candidato)
		}
	}
}

func TestCandidatosNomeUsuarioSemLetraLatinaUsaOEmail(t *testing.T) {
	for _, nome := range []string{"李明", "😀", ""} {
		got := candidatosNomeUsuario(nome, "maria.silva@x.com")
		if len(got) == 0 || got[0] != "mariasilva" && got[0] != "maria.silva" {
			t.Errorf("candidatosNomeUsuario(%q, maria.silva@x.com) = %v, esperava usar o e-mail", nome, got)
		}
	}
}

func TestCandidatosNomeUsuarioSemPontoDuplo(t *testing.T) {
	got := candidatosNomeUsuario("Ana 李 Souza", "a@x.com")
	if len(got) < 2 || got[1] != "ana.souza" {
		t.Errorf("candidatos %v, esperava ana.souza em segundo", got)
	}
}

func TestMinhaContaSugereONomeLivre(t *testing.T) {
	repo := novoRepoFalso()
	a := contaPendente(repo, "Ana Souza", "ana@x.com")
	contaComNome(repo, "anasouza")

	c, err := NewService(repo, &albunsFalsos{}, &escutasFalsas{}).MinhaConta(context.Background(), a)
	if err != nil {
		t.Fatalf("MinhaConta: %v", err)
	}

	if c.NomeUsuarioSugerido != "ana.souza" {
		t.Errorf("sugestão %q, esperava %q (anasouza já está em uso)", c.NomeUsuarioSugerido, "ana.souza")
	}
	if !c.PrimeiroAcessoPendente || c.NomeUsuario != nil || c.NomeUsuarioTrocavelEm != nil {
		t.Errorf("conta pendente com dados de primeiro acesso: %+v", c)
	}
	if !reflect.DeepEqual(c.TermosPendentes, versoesVigentes) {
		t.Errorf("termos pendentes %v, esperava todos os vigentes", c.TermosPendentes)
	}
}

func TestMinhaContaSugestaoPulaNomeReservado(t *testing.T) {
	repo := novoRepoFalso()
	a := contaPendente(repo, "Admin", "admin@x.com")

	c, err := NewService(repo, &albunsFalsos{}, &escutasFalsas{}).MinhaConta(context.Background(), a)
	if err != nil {
		t.Fatalf("MinhaConta: %v", err)
	}

	if c.NomeUsuarioSugerido == "admin" || problemaNomeUsuario(c.NomeUsuarioSugerido) != "" {
		t.Errorf("sugestão %q deveria ser válida e não reservada", c.NomeUsuarioSugerido)
	}
}

func TestMinhaContaDeContaApagada(t *testing.T) {
	_, err := NewService(novoRepoFalso(), &albunsFalsos{}, &escutasFalsas{}).MinhaConta(context.Background(), ator.Ator{UsuarioID: uuid.Must(uuid.NewV7())})
	if !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Fatalf("esperava errUsuarioNaoEncontrado, veio %v", err)
	}
}

func TestConcluirPrimeiroAcesso(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	a := contaPendente(repo, "Ana Souza", "ana@x.com")
	p := primeiroAcessoValido()
	p.NomeExibicao = "  Ana S.  "

	c, err := svc.ConcluirPrimeiroAcesso(context.Background(), a, p)
	if err != nil {
		t.Fatalf("ConcluirPrimeiroAcesso: %v", err)
	}

	if c.PrimeiroAcessoPendente || c.NomeUsuario == nil || *c.NomeUsuario != "ana.souza" {
		t.Errorf("primeiro acesso não ficou concluído: %+v", c)
	}
	if c.NomeExibicao != "Ana S." {
		t.Errorf("nome de exibição %q, esperava sem os espaços das pontas", c.NomeExibicao)
	}
	if want := agora.Add(30 * 24 * time.Hour); c.NomeUsuarioTrocavelEm == nil || !c.NomeUsuarioTrocavelEm.Equal(want) {
		t.Errorf("nome trocável em %v, esperava %v", c.NomeUsuarioTrocavelEm, want)
	}
	if len(c.TermosPendentes) != 0 || c.NomeUsuarioSugerido != "" {
		t.Errorf("depois do primeiro acesso não deveria ter termos pendentes nem sugestão: %+v", c)
	}

	if _, err := svc.ConcluirPrimeiroAcesso(context.Background(), a, p); !errors.Is(err, errPrimeiroAcessoJaConcluido) {
		t.Errorf("segunda vez: esperava errPrimeiroAcessoJaConcluido, veio %v", err)
	}
}

func TestConcluirPrimeiroAcessoComNomeEmUso(t *testing.T) {
	repo := novoRepoFalso()
	a := contaPendente(repo, "Ana Souza", "ana@x.com")
	contaComNome(repo, "ana.souza")

	_, err := NewService(repo, &albunsFalsos{}, &escutasFalsas{}).ConcluirPrimeiroAcesso(context.Background(), a, primeiroAcessoValido())

	if !errors.Is(err, errNomeUsuarioEmUso) {
		t.Fatalf("esperava errNomeUsuarioEmUso, veio %v", err)
	}
}

func TestConcluirPrimeiroAcessoValidaOsCampos(t *testing.T) {
	versaoAntiga := []Aceite{{Documento: "termos", Versao: "2020-01-01"}, versoesVigentes[1]}
	casos := map[string]struct {
		estragar func(*PrimeiroAcesso)
		campos   validacao.Erros
	}{
		"nome de usuário vazio":                {func(p *PrimeiroAcesso) { p.NomeUsuario = "" }, validacao.Erros{"nomeUsuario": "obrigatorio"}},
		"nome de usuário maiúsculo":            {func(p *PrimeiroAcesso) { p.NomeUsuario = "Ana" }, validacao.Erros{"nomeUsuario": "nomeUsuarioInvalido"}},
		"nome de usuário curto":                {func(p *PrimeiroAcesso) { p.NomeUsuario = "an" }, validacao.Erros{"nomeUsuario": "nomeUsuarioInvalido"}},
		"nome de usuário reservado":            {func(p *PrimeiroAcesso) { p.NomeUsuario = "admin" }, validacao.Erros{"nomeUsuario": "reservado"}},
		"nome de exibição só espaço":           {func(p *PrimeiroAcesso) { p.NomeExibicao = "   " }, validacao.Erros{"nomeExibicao": "obrigatorio"}},
		"nome de exibição com quebra de linha": {func(p *PrimeiroAcesso) { p.NomeExibicao = "Ana\nSouza" }, validacao.Erros{"nomeExibicao": "caractereInvalido"}},
		"nome de exibição com nulo":            {func(p *PrimeiroAcesso) { p.NomeExibicao = "Ana\x00" }, validacao.Erros{"nomeExibicao": "caractereInvalido"}},
		"nome de exibição com 31":              {func(p *PrimeiroAcesso) { p.NomeExibicao = "Conceição Aparecida da Conceiçã" }, validacao.Erros{"nomeExibicao": "muitoLongo"}},
		"sem aceites":                          {func(p *PrimeiroAcesso) { p.Aceites = nil }, validacao.Erros{"aceites": "obrigatorio"}},
		"aceite de versão antiga":              {func(p *PrimeiroAcesso) { p.Aceites = versaoAntiga }, validacao.Erros{"aceites": "obrigatorio"}},
		"sem declarar a idade":                 {func(p *PrimeiroAcesso) { p.DeclaroIdadeMinima = false }, validacao.Erros{"declaroIdadeMinima": "obrigatorio"}},
		"tudo errado de uma vez": {func(p *PrimeiroAcesso) { *p = PrimeiroAcesso{} }, validacao.Erros{
			"nomeUsuario": "obrigatorio", "nomeExibicao": "obrigatorio", "aceites": "obrigatorio", "declaroIdadeMinima": "obrigatorio",
		}},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			repo := novoRepoFalso()
			a := contaPendente(repo, "Ana Souza", "ana@x.com")
			p := primeiroAcessoValido()
			c.estragar(&p)

			_, err := NewService(repo, &albunsFalsos{}, &escutasFalsas{}).ConcluirPrimeiroAcesso(context.Background(), a, p)

			var campos validacao.Erros
			if !errors.As(err, &campos) || !reflect.DeepEqual(campos, c.campos) {
				t.Fatalf("esperava %v, veio %v", c.campos, err)
			}
			if !repo.usuarios[a.UsuarioID].PrimeiroAcessoPendente() || len(repo.aceites) != 0 {
				t.Error("gravou algo mesmo com erro de validação")
			}
		})
	}
}

func TestNomeUsuarioDisponivel(t *testing.T) {
	repo := novoRepoFalso()
	contaComNome(repo, "ana")
	a := contaPendente(repo, "Bia", "bia@x.com")
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	casos := map[string]Disponibilidade{
		"bia":   {Disponivel: true},
		"ana":   {Motivo: "emUso"},
		"Bia":   {Motivo: "invalido"},
		"1bia":  {Motivo: "invalido"},
		"admin": {Motivo: "reservado"},
	}
	for valor, want := range casos {
		got, err := svc.NomeUsuarioDisponivel(context.Background(), a, valor)
		if err != nil {
			t.Fatalf("NomeUsuarioDisponivel(%q): %v", valor, err)
		}
		if got != want {
			t.Errorf("NomeUsuarioDisponivel(%q) = %+v, esperava %+v", valor, got, want)
		}
	}
}

func TestVersaoNovaDosTermosFicaPendenteAteAceitar(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	a := contaPendente(repo, "Ana Souza", "ana@x.com")
	if _, err := svc.ConcluirPrimeiroAcesso(context.Background(), a, primeiroAcessoValido()); err != nil {
		t.Fatalf("ConcluirPrimeiroAcesso: %v", err)
	}

	// Os termos ganham versão nova depois do primeiro acesso.
	original := versoesVigentes
	t.Cleanup(func() { versoesVigentes = original })
	termosNovos := Aceite{Documento: "termos", Versao: "2027-03-01"}
	versoesVigentes = []Aceite{termosNovos, original[1]}

	c, err := svc.MinhaConta(context.Background(), a)
	if err != nil {
		t.Fatalf("MinhaConta: %v", err)
	}
	if !reflect.DeepEqual(c.TermosPendentes, []Aceite{termosNovos}) {
		t.Fatalf("termos pendentes %v, esperava só os termos novos", c.TermosPendentes)
	}

	if err := svc.AceitarTermos(context.Background(), a, []Aceite{original[0]}); !errors.As(err, new(validacao.Erros)) {
		t.Errorf("aceitar a versão antiga deveria dar erro de validação, veio %v", err)
	}
	if err := svc.AceitarTermos(context.Background(), a, []Aceite{termosNovos}); err != nil {
		t.Fatalf("AceitarTermos: %v", err)
	}
	if c, _ := svc.MinhaConta(context.Background(), a); len(c.TermosPendentes) != 0 {
		t.Errorf("depois de aceitar, ainda pendente: %v", c.TermosPendentes)
	}
}

func TestConferirCadastro(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	a := contaPendente(repo, "Ana Souza", "ana@x.com")

	if err := svc.ConferirCadastro(context.Background(), a); !errors.Is(err, errPrimeiroAcessoPendente) {
		t.Fatalf("antes do primeiro acesso: esperava errPrimeiroAcessoPendente, veio %v", err)
	}

	if _, err := svc.ConcluirPrimeiroAcesso(context.Background(), a, primeiroAcessoValido()); err != nil {
		t.Fatalf("ConcluirPrimeiroAcesso: %v", err)
	}
	if err := svc.ConferirCadastro(context.Background(), a); err != nil {
		t.Fatalf("com tudo em dia: esperava nil, veio %v", err)
	}

	original := versoesVigentes
	t.Cleanup(func() { versoesVigentes = original })
	versoesVigentes = []Aceite{original[0], {Documento: "privacidade", Versao: "2027-03-01"}}
	if err := svc.ConferirCadastro(context.Background(), a); !errors.Is(err, errTermosPendentes) {
		t.Fatalf("com versão nova da privacidade: esperava errTermosPendentes, veio %v", err)
	}

	sumida := ator.Ator{UsuarioID: uuid.Must(uuid.NewV7())}
	if err := svc.ConferirCadastro(context.Background(), sumida); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Fatalf("conta apagada: esperava errUsuarioNaoEncontrado, veio %v", err)
	}
}

func TestContaApagadaComTokenAindaValido(t *testing.T) {
	svc := NewService(novoRepoFalso(), &albunsFalsos{}, &escutasFalsas{})
	sumida := ator.Ator{UsuarioID: uuid.Must(uuid.NewV7())}
	ctx := context.Background()

	if _, err := svc.ConcluirPrimeiroAcesso(ctx, sumida, primeiroAcessoValido()); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("primeiro acesso: esperava errUsuarioNaoEncontrado, veio %v", err)
	}
	if err := svc.AceitarTermos(ctx, sumida, append([]Aceite(nil), versoesVigentes...)); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("aceites: esperava errUsuarioNaoEncontrado, veio %v", err)
	}
	if _, err := svc.NomeUsuarioDisponivel(ctx, sumida, "bia"); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("disponibilidade: esperava errUsuarioNaoEncontrado, veio %v", err)
	}
}

// contaComPerfil cria uma conta com o primeiro acesso feito em definidoEm.
func contaComPerfil(repo *repoFalso, nomeUsuario string, definidoEm time.Time) ator.Ator {
	id := uuid.Must(uuid.NewV7())
	repo.usuarios[id] = &Usuario{ID: id, Email: nomeUsuario + "@x.com", NomeExibicao: "Ana", NomeUsuario: &nomeUsuario, NomeUsuarioDefinidoEm: &definidoEm}
	return ator.Ator{UsuarioID: id, SessaoID: uuid.Must(uuid.NewV7())}
}

func ptr[T any](v T) *T { return &v }

func TestAlterarConta(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	a := contaComPerfil(repo, "ana.souza", agora.Add(-31*24*time.Hour))

	c, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{
		NomeExibicao: ptr("  Ana S.  "), NomeUsuario: ptr("ana_s"), Bio: ptr("  ouço de tudo\nmenos sertanejo  "),
	})
	if err != nil {
		t.Fatalf("AlterarConta: %v", err)
	}
	if c.NomeExibicao != "Ana S." || *c.NomeUsuario != "ana_s" || c.Bio != "ouço de tudo\nmenos sertanejo" {
		t.Errorf("conta = %+v", c)
	}
	if want := agora.Add(intervaloTrocaNomeUsuario); !c.NomeUsuarioTrocavelEm.Equal(want) {
		t.Errorf("trocável em %v, esperava %v (a troca reinicia o prazo)", c.NomeUsuarioTrocavelEm, want)
	}

	// Só a bio: o resto fica, e bio vazia limpa.
	c, err = svc.AlterarConta(context.Background(), a, AlteracaoConta{Bio: ptr("   ")})
	if err != nil || c.Bio != "" || c.NomeExibicao != "Ana S." || *c.NomeUsuario != "ana_s" {
		t.Errorf("erro = %v, conta = %+v", err, c)
	}
}

func TestAlterarContaNomeUsuarioAntesDoPrazo(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	a := contaComPerfil(repo, "ana.souza", agora.Add(-29*24*time.Hour))

	_, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{NomeUsuario: ptr("ana_s"), Bio: ptr("oi")})
	var campos validacao.Erros
	if !errors.As(err, &campos) || !reflect.DeepEqual(campos, validacao.Erros{"nomeUsuario": "trocaNomeUsuarioCedo"}) {
		t.Fatalf("erro = %v", err)
	}
	if repo.alteracoes != 0 || repo.usuarios[a.UsuarioID].Bio != "" {
		t.Error("gravou mesmo com erro de validação")
	}

	// O mesmo nome de agora não é troca: passa, e o prazo não reinicia.
	c, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{NomeUsuario: ptr("ana.souza"), Bio: ptr("oi")})
	if err != nil || c.Bio != "oi" {
		t.Fatalf("erro = %v, conta = %+v", err, c)
	}
	if want := agora.Add(-29 * 24 * time.Hour).Add(intervaloTrocaNomeUsuario); !c.NomeUsuarioTrocavelEm.Equal(want) {
		t.Errorf("trocável em %v, esperava %v", c.NomeUsuarioTrocavelEm, want)
	}
}

func TestAlterarContaTrocaConcorrenteFuraPrazo(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	a := contaComPerfil(repo, "ana.souza", agora.Add(-31*24*time.Hour))
	// Outra request troca o nome depois da leitura desta: a gravação recusa pelo prazo.
	repo.antesDeAlterar = func() {
		repo.usuarios[a.UsuarioID].NomeUsuarioDefinidoEm = ptr(agora.Add(-time.Hour))
		repo.usuarios[a.UsuarioID].NomeUsuario = ptr("ana.outro")
	}

	_, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{NomeUsuario: ptr("ana_s")})
	var campos validacao.Erros
	if !errors.As(err, &campos) || campos["nomeUsuario"] != "trocaNomeUsuarioCedo" {
		t.Fatalf("erro = %v", err)
	}
	if *repo.usuarios[a.UsuarioID].NomeUsuario != "ana.outro" {
		t.Error("a troca desta request passou por cima da outra")
	}
}

func TestAlterarContaValida(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now().Add(-60*24*time.Hour))
	contaComPerfil(repo, "bia", time.Now().Add(-60*24*time.Hour))

	_, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{
		NomeExibicao: ptr(" "), NomeUsuario: ptr("Ana!"), Bio: ptr(strings.Repeat("á", 161)),
	})
	want := validacao.Erros{"nomeExibicao": "obrigatorio", "nomeUsuario": "nomeUsuarioInvalido", "bio": "muitoLongo"}
	var campos validacao.Erros
	if !errors.As(err, &campos) || !reflect.DeepEqual(campos, want) {
		t.Fatalf("erro = %v, esperava %v", err, want)
	}

	_, err = svc.AlterarConta(context.Background(), a, AlteracaoConta{NomeUsuario: ptr("admin"), Bio: ptr("oi\x00"), NomeExibicao: ptr("Ana\nSouza")})
	want = validacao.Erros{"nomeExibicao": "caractereInvalido", "nomeUsuario": "reservado", "bio": "caractereInvalido"}
	if !errors.As(err, &campos) || !reflect.DeepEqual(campos, want) {
		t.Fatalf("erro = %v, esperava %v", err, want)
	}

	if _, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{NomeUsuario: ptr("bia")}); !errors.Is(err, errNomeUsuarioEmUso) {
		t.Fatalf("nome em uso: erro = %v", err)
	}
}

func TestAlterarContaPendenteEApagada(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	pendente := contaPendente(repo, "Ana Souza", "ana@x.com")
	if _, err := svc.AlterarConta(context.Background(), pendente, AlteracaoConta{Bio: ptr("oi")}); !errors.Is(err, errPrimeiroAcessoPendente) {
		t.Fatalf("pendente: erro = %v", err)
	}
	apagada := ator.Ator{UsuarioID: uuid.Must(uuid.NewV7())}
	if _, err := svc.AlterarConta(context.Background(), apagada, AlteracaoConta{Bio: ptr("oi")}); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Fatalf("apagada: erro = %v", err)
	}
	if repo.alteracoes != 0 {
		t.Error("gravou para conta pendente ou apagada")
	}
}

func TestAlterarContaBio(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now())
	for _, bio := range []string{"a\tb\r\nc", strings.Repeat("é", 160)} {
		c, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{Bio: ptr(bio)})
		if err != nil || c.Bio != bio {
			t.Fatalf("bio %q: erro = %v, gravada %q", bio, err, c.Bio)
		}
	}
}

func TestAlterarContaSemCampoNaoGrava(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now())
	if _, err := svc.AlterarConta(context.Background(), a, AlteracaoConta{}); err != nil || repo.alteracoes != 0 {
		t.Fatalf("erro = %v, gravações = %d", err, repo.alteracoes)
	}
}

func titulosDe(f Favoritos) []string {
	t := make([]string, 0, len(f.Albuns))
	for _, a := range f.Albuns {
		t = append(t, a.Titulo)
	}
	return t
}

func TestSalvarFavoritos(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now())
	b := contaComPerfil(repo, "bia", time.Now())
	if _, err := svc.SalvarFavoritos(context.Background(), b, NovosFavoritos{Albuns: mbids(4)}); err != nil {
		t.Fatalf("salvar da outra conta: %v", err)
	}

	f, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: mbids(2, 0, 3, 1)})
	if err != nil {
		t.Fatalf("salvar: %v", err)
	}
	want := []string{"Construção", "Clube da Esquina", "Acabou Chorare", "Abbey Road"}
	if got := titulosDe(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("devolveu %v, esperava %v", got, want)
	}
	if f.Albuns[0].CapaURL == nil || *f.Albuns[0].Ano != 1972 {
		t.Errorf("resumo incompleto: %+v", f.Albuns[0])
	}
	lido, err := svc.Favoritos(context.Background(), a)
	if err != nil || !reflect.DeepEqual(lido, f) {
		t.Fatalf("GET difere do PUT: %+v, erro = %v", lido, err)
	}

	// Tirar o 2º faz os de baixo subirem.
	f, err = svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: mbids(2, 3, 1)})
	if err != nil || !reflect.DeepEqual(titulosDe(f), []string{"Construção", "Acabou Chorare", "Abbey Road"}) {
		t.Fatalf("depois de remover: %v, erro = %v", titulosDe(f), err)
	}

	// Lista vazia limpa o top 4 e não mexe no da outra pessoa.
	if f, err = svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: []uuid.UUID{}}); err != nil || len(f.Albuns) != 0 {
		t.Fatalf("limpar: %+v, erro = %v", f, err)
	}
	if lido, _ = svc.Favoritos(context.Background(), a); lido.Albuns == nil || len(lido.Albuns) != 0 {
		t.Errorf("top 4 limpo deveria vir como lista vazia, veio %#v", lido.Albuns)
	}
	if lido, _ = svc.Favoritos(context.Background(), b); !reflect.DeepEqual(titulosDe(lido), []string{"Tropicália"}) {
		t.Errorf("top 4 da outra conta mudou: %v", titulosDe(lido))
	}
}

func TestSalvarFavoritosValida(t *testing.T) {
	repo := novoRepoFalso()
	albuns := &albunsFalsos{}
	svc := NewService(repo, albuns, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now())

	for _, c := range []struct {
		nome   string
		albuns []uuid.UUID
		codigo string
	}{
		{"sem a lista", nil, "obrigatorio"},
		{"cinco", mbids(0, 1, 2, 3, 4), "favoritosDemais"},
		{"repetido", mbids(0, 1, 0), "favoritoRepetido"},
		{"mbid zerado", []uuid.UUID{catalogoTeste[0].MBID, uuid.Nil}, "obrigatorio"},
	} {
		_, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: c.albuns})
		var campos validacao.Erros
		if !errors.As(err, &campos) || !reflect.DeepEqual(campos, validacao.Erros{"albuns": c.codigo}) {
			t.Errorf("%s: erro = %v, esperava %s", c.nome, err, c.codigo)
		}
	}
	// Entrada inválida não gasta chamada ao MusicBrainz nem grava.
	if albuns.chamadas != 0 || repo.gravacoesFavoritos != 0 {
		t.Errorf("chamadas ao catálogo = %d, gravações = %d", albuns.chamadas, repo.gravacoesFavoritos)
	}
}

func TestSalvarFavoritosMBIDsMescladosContamComoRepetidos(t *testing.T) {
	repo := novoRepoFalso()
	antigo := uuid.Must(uuid.NewV7()).String()
	svc := NewService(repo, &albunsFalsos{mesclados: map[string]string{antigo: catalogoTeste[1].MBID.String()}}, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now())

	_, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: []uuid.UUID{catalogoTeste[1].MBID, uuid.MustParse(antigo)}})
	var campos validacao.Erros
	if !errors.As(err, &campos) || campos["albuns"] != "favoritoRepetido" {
		t.Fatalf("erro = %v", err)
	}
	if repo.gravacoesFavoritos != 0 {
		t.Error("gravou mesmo com álbum repetido")
	}
}

func TestSalvarFavoritosErrosDoCatalogo(t *testing.T) {
	repo := novoRepoFalso()
	albuns := &albunsFalsos{}
	svc := NewService(repo, albuns, &escutasFalsas{})
	a := contaComPerfil(repo, "ana.souza", time.Now())
	if _, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: mbids(0, 1)}); err != nil {
		t.Fatalf("salvar: %v", err)
	}

	// Um álbum que não existe derruba o save inteiro: o top 4 de antes fica.
	_, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: []uuid.UUID{catalogoTeste[2].MBID, uuid.Must(uuid.NewV7())}})
	if !errors.Is(err, catalogo.ErrAlbumNaoEncontrado) {
		t.Fatalf("álbum inexistente: erro = %v", err)
	}
	albuns.erro = catalogo.ErrCatalogoIndisponivel
	if _, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: mbids(3)}); !errors.Is(err, catalogo.ErrCatalogoIndisponivel) {
		t.Fatalf("catálogo fora: erro = %v", err)
	}
	if lido, _ := svc.Favoritos(context.Background(), a); !reflect.DeepEqual(titulosDe(lido), []string{"Clube da Esquina", "Abbey Road"}) {
		t.Errorf("top 4 mudou depois de falhar: %v", titulosDe(lido))
	}

	apagada := ator.Ator{UsuarioID: uuid.Must(uuid.NewV7())}
	albuns.erro = nil
	if _, err := svc.SalvarFavoritos(context.Background(), apagada, NovosFavoritos{Albuns: mbids(0)}); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Fatalf("conta apagada: erro = %v", err)
	}
}

func TestExcluirConta(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	a := contaComPerfil(repo, "ana.souza", agora)
	b := contaComPerfil(repo, "bia", agora)

	for confirmacao, codigo := range map[string]string{"": "obrigatorio", "  ": "obrigatorio", "bia": "confirmacaoIncorreta", "Ana.Souza": "confirmacaoIncorreta"} {
		err := svc.ExcluirConta(context.Background(), a, ExclusaoConta{Confirmacao: confirmacao})
		var campos validacao.Erros
		if !errors.As(err, &campos) || !reflect.DeepEqual(campos, validacao.Erros{"confirmacao": codigo}) {
			t.Errorf("confirmação %q: erro = %v, esperava %s", confirmacao, err, codigo)
		}
	}
	if len(repo.sessoesRevogadas) != 0 {
		t.Fatal("agendou com a confirmação errada")
	}

	if err := svc.ExcluirConta(context.Background(), a, ExclusaoConta{Confirmacao: " ana.souza "}); err != nil {
		t.Fatalf("excluir: %v", err)
	}
	if got := repo.usuarios[a.UsuarioID].ExclusaoAgendadaEm; got == nil || !got.Equal(agora.Add(7*24*time.Hour)) {
		t.Errorf("exclusão agendada para %v", got)
	}
	if !reflect.DeepEqual(repo.sessoesRevogadas, []uuid.UUID{a.UsuarioID}) {
		t.Errorf("sessões revogadas de %v", repo.sessoesRevogadas)
	}
	if repo.usuarios[b.UsuarioID].ExclusaoAgendadaEm != nil {
		t.Error("a outra conta foi marcada junto")
	}

	// O access token que sobrou deixa de valer em tudo, até no pedido repetido.
	if _, err := svc.MinhaConta(context.Background(), a); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("minha conta: erro = %v", err)
	}
	if err := svc.ConferirCadastro(context.Background(), a); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("cadastro: erro = %v", err)
	}
	if err := svc.ExcluirConta(context.Background(), a, ExclusaoConta{Confirmacao: "ana.souza"}); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("excluir de novo: erro = %v", err)
	}
	if _, err := svc.Exportar(context.Background(), a); !errors.Is(err, errUsuarioNaoEncontrado) {
		t.Errorf("exportar: erro = %v", err)
	}
}

func TestExcluirEExportarComPrimeiroAcessoPendente(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	p := contaPendente(repo, "Ana", "ana@x.com")
	if err := svc.ExcluirConta(context.Background(), p, ExclusaoConta{Confirmacao: "ana"}); !errors.Is(err, errPrimeiroAcessoPendente) {
		t.Errorf("excluir: erro = %v", err)
	}
	if _, err := svc.Exportar(context.Background(), p); !errors.Is(err, errPrimeiroAcessoPendente) {
		t.Errorf("exportar: erro = %v", err)
	}
}

func TestApagarContasVencidas(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	vencida := contaComPerfil(repo, "vencida", agora)
	aindaNao := contaComPerfil(repo, "ainda.nao", agora)
	ativa := contaComPerfil(repo, "ativa", agora)
	repo.usuarios[vencida.UsuarioID].ExclusaoAgendadaEm = ptr(agora.Add(-time.Minute))
	repo.usuarios[aindaNao.UsuarioID].ExclusaoAgendadaEm = ptr(agora.Add(time.Minute))

	n, err := svc.ApagarContasVencidas(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("apagadas = %d, erro = %v", n, err)
	}
	if _, ok := repo.usuarios[vencida.UsuarioID]; ok {
		t.Error("a conta vencida ficou")
	}
	if _, ok := repo.usuarios[aindaNao.UsuarioID]; !ok {
		t.Error("apagou antes de vencer")
	}
	if _, ok := repo.usuarios[ativa.UsuarioID]; !ok {
		t.Error("apagou uma conta ativa")
	}
}

func TestExportar(t *testing.T) {
	repo := novoRepoFalso()
	svc := NewService(repo, &albunsFalsos{}, &escutasFalsas{})
	agora := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	svc.agora = func() time.Time { return agora }
	// Lida do banco no fuso do processo: a exportação devolve em UTC, como o resto da API.
	a := contaComPerfil(repo, "ana.souza", agora.Add(-time.Hour).In(time.FixedZone("BRT", -3*60*60)))
	contaComPerfil(repo, "bia", agora)
	repo.usuarios[a.UsuarioID].Bio = "oi"
	// Só a versão antiga dos termos aceita: termos pendentes não bloqueiam a exportação.
	aceitoEm := agora.Add(-48 * time.Hour)
	repo.aceites = append(repo.aceites, AceiteTermo{UsuarioID: a.UsuarioID, Documento: "termos", Versao: "2020-01-01", AceitoEm: aceitoEm})
	if _, err := svc.SalvarFavoritos(context.Background(), a, NovosFavoritos{Albuns: mbids(1, 0)}); err != nil {
		t.Fatal(err)
	}
	brt := time.FixedZone("BRT", -3*60*60)
	repo.identidades = append(repo.identidades,
		&Identidade{UsuarioID: a.UsuarioID, Provedor: "google", Sub: "123", Email: "ana.souza@x.com", CriadoEm: agora.In(brt)},
		&Identidade{UsuarioID: uuid.Must(uuid.NewV7()), Provedor: "google", Sub: "999", Email: "outra@x.com"})
	repo.sessoes = map[uuid.UUID][]SessaoExportada{a.UsuarioID: {
		{UserAgent: "Firefox", CriadoEm: agora.In(brt), UltimoUsoEm: agora.In(brt), ExpiraEm: agora.In(brt), RevogadaEm: ptr(agora.In(brt)), MotivoRevogacao: ptr("logout")},
	}}

	x, err := svc.Exportar(context.Background(), a)
	if err != nil {
		t.Fatalf("exportar: %v", err)
	}
	if x.Conta.ID != a.UsuarioID || x.Conta.Email != "ana.souza@x.com" || x.Conta.NomeUsuario != "ana.souza" || x.Conta.Bio != "oi" ||
		!x.Conta.NomeUsuarioDefinidoEm.Equal(agora.Add(-time.Hour)) || x.Conta.NomeUsuarioDefinidoEm.Location() != time.UTC || !x.ExportadoEm.Equal(agora) {
		t.Errorf("conta: %+v, exportado em %v", x.Conta, x.ExportadoEm)
	}
	if want := []AceiteExportado{{Documento: "termos", Versao: "2020-01-01", AceitoEm: aceitoEm}}; !reflect.DeepEqual(x.Aceites, want) {
		t.Errorf("aceites: %+v", x.Aceites)
	}
	if got := titulosDe(Favoritos{Albuns: x.Favoritos}); !reflect.DeepEqual(got, []string{"Abbey Road", "Clube da Esquina"}) {
		t.Errorf("favoritos: %v", got)
	}
	if len(x.Escutas) != 1 || x.Escutas[0].ID != a.UsuarioID {
		t.Errorf("escutas de outra conta: %+v", x.Escutas)
	}
	if len(x.Identidades) != 1 || x.Identidades[0].Sub != "123" || x.Identidades[0].CriadoEm.Location() != time.UTC {
		t.Errorf("identidades: %+v", x.Identidades)
	}
	if len(x.Sessoes) != 1 || x.Sessoes[0].UserAgent != "Firefox" || *x.Sessoes[0].MotivoRevogacao != "logout" ||
		x.Sessoes[0].CriadoEm.Location() != time.UTC || x.Sessoes[0].RevogadaEm.Location() != time.UTC {
		t.Errorf("sessões: %+v", x.Sessoes)
	}
}
