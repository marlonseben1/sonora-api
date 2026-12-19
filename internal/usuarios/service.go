package usuarios

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/marlonseben1/sonora-api/internal/catalogo"
	"github.com/marlonseben1/sonora-api/internal/escutas"
	"github.com/marlonseben1/sonora-api/internal/platform/ator"
	"github.com/marlonseben1/sonora-api/internal/platform/validacao"
)

const (
	// tamanhoMaxNomeExibicao é o limite do nome de exibição, em caracteres (não bytes).
	tamanhoMaxNomeExibicao = 30
	// tamanhoMaxBio é o limite da bio, em caracteres. A bio aceita quebra de linha.
	tamanhoMaxBio = 160
)

type repositorio interface {
	BuscarPorIdentidade(ctx context.Context, provedor, sub string) (Usuario, Identidade, bool, error)
	RegistrarLogin(ctx context.Context, usuarioID, identidadeID uuid.UUID, email string, agora time.Time) error
	Criar(ctx context.Context, u Usuario, idt Identidade) error
	BuscarPorID(ctx context.Context, id uuid.UUID) (Usuario, bool, error)
	BuscarPorNomeUsuario(ctx context.Context, nome string) (Usuario, bool, error)
	Aceites(ctx context.Context, usuarioID uuid.UUID) ([]AceiteTermo, error)
	NomeUsuarioEmUso(ctx context.Context, nome string) (bool, error)
	ConcluirPrimeiroAcesso(ctx context.Context, usuarioID uuid.UUID, nomeUsuario, nomeExibicao string, aceites []AceiteTermo, agora time.Time) error
	RegistrarAceites(ctx context.Context, aceites []AceiteTermo) error
	AlterarConta(ctx context.Context, usuarioID uuid.UUID, m mudancaConta, agora time.Time) error
	Favoritos(ctx context.Context, usuarioID uuid.UUID) ([]AlbumDoTop, error)
	SubstituirFavoritos(ctx context.Context, usuarioID uuid.UUID, albumIDs []uuid.UUID) error
	Identidades(ctx context.Context, usuarioID uuid.UUID) ([]Identidade, error)
	Sessoes(ctx context.Context, usuarioID uuid.UUID) ([]SessaoExportada, error)
	AgendarExclusao(ctx context.Context, usuarioID uuid.UUID, apagarEm, agora time.Time) error
	ApagarContasVencidas(ctx context.Context, agora time.Time) (int64, error)
}

type copiasDeAlbum interface {
	Garantir(ctx context.Context, mbid string) (catalogo.AlbumCopiado, error)
}

type escutasDaConta interface {
	TodasDe(ctx context.Context, usuarioID uuid.UUID) ([]escutas.Escuta, error)
}

// Service tem as regras da conta.
type Service struct {
	repo    repositorio
	albuns  copiasDeAlbum
	escutas escutasDaConta
	agora   func() time.Time
}

// NewService cria o Service. albuns copia do MusicBrainz os álbuns do top 4 que ainda não têm
// cópia local; escutas entra na exportação dos dados.
func NewService(repo repositorio, albuns copiasDeAlbum, e escutasDaConta) *Service {
	return &Service{repo: repo, albuns: albuns, escutas: e, agora: time.Now}
}

// EntrarComGoogle acha a conta da pessoa ou cria uma nova. Entrar numa conta com exclusão
// agendada cancela a exclusão.
func (s *Service) EntrarComGoogle(ctx context.Context, g ContaGoogle) (Usuario, error) {
	agora := s.agora().UTC()

	u, idt, ok, err := s.repo.BuscarPorIdentidade(ctx, provedorGoogle, g.Sub)
	if err != nil {
		return Usuario{}, err
	}
	if ok {
		return s.registrarLogin(ctx, u, idt, g.Email, agora)
	}

	u = Usuario{
		ID:    uuid.Must(uuid.NewV7()),
		Email: g.Email,
		// Até o primeiro acesso, o nome do Google faz as vezes de nome de exibição e já
		// preenche o campo na tela do primeiro acesso.
		NomeExibicao: nomeExibicaoInicial(g.Nome, g.Email),
		CriadoEm:     agora,
		AtualizadoEm: agora,
	}
	idt = Identidade{
		ID:        uuid.Must(uuid.NewV7()),
		UsuarioID: u.ID,
		Provedor:  provedorGoogle,
		Sub:       g.Sub,
		Email:     g.Email,
		CriadoEm:  agora,
	}
	err = s.repo.Criar(ctx, u, idt)
	if errors.Is(err, errIdentidadeJaExiste) {
		// Duas requests do primeiro login ao mesmo tempo (ex.: duas abas): a outra criou a
		// conta antes. Segue com a que já existe.
		u, idt, ok, err = s.repo.BuscarPorIdentidade(ctx, provedorGoogle, g.Sub)
		if err != nil {
			return Usuario{}, err
		}
		if !ok {
			return Usuario{}, fmt.Errorf("conta sumiu logo depois de criada: %w", errIdentidadeJaExiste)
		}
		return s.registrarLogin(ctx, u, idt, g.Email, agora)
	}
	if err != nil {
		return Usuario{}, err
	}
	return u, nil
}

func (s *Service) registrarLogin(ctx context.Context, u Usuario, idt Identidade, email string, agora time.Time) (Usuario, error) {
	if err := s.repo.RegistrarLogin(ctx, u.ID, idt.ID, email, agora); err != nil {
		return Usuario{}, err
	}
	u.Email = email
	u.ExclusaoAgendadaEm = nil
	return u, nil
}

// MinhaConta devolve a conta de quem chamou. Enquanto o primeiro acesso está pendente,
// traz também uma sugestão de nome de usuário que está livre agora.
func (s *Service) MinhaConta(ctx context.Context, a ator.Ator) (Conta, error) {
	u, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return Conta{}, err
	}
	if !ok {
		return Conta{}, errUsuarioNaoEncontrado
	}
	aceites, err := s.repo.Aceites(ctx, u.ID)
	if err != nil {
		return Conta{}, err
	}

	c := Conta{
		ID:                     u.ID,
		Email:                  u.Email,
		NomeExibicao:           u.NomeExibicao,
		NomeUsuario:            u.NomeUsuario,
		Bio:                    u.Bio,
		PrimeiroAcessoPendente: u.PrimeiroAcessoPendente(),
		TermosPendentes:        termosPendentes(aceites),
	}
	if u.NomeUsuarioDefinidoEm != nil {
		trocavel := u.NomeUsuarioDefinidoEm.Add(intervaloTrocaNomeUsuario).UTC()
		c.NomeUsuarioTrocavelEm = &trocavel
	}
	if c.PrimeiroAcessoPendente {
		if c.NomeUsuarioSugerido, err = s.sugerirNomeUsuario(ctx, u); err != nil {
			return Conta{}, err
		}
	}
	return c, nil
}

// sugerirNomeUsuario devolve o primeiro candidato livre, ou "" se nenhum estava. A sugestão
// não reserva o nome: alguém pode pegá-lo antes, e aí o primeiro acesso responde emUso.
func (s *Service) sugerirNomeUsuario(ctx context.Context, u Usuario) (string, error) {
	nomeGoogle := u.NomeExibicao // até o primeiro acesso, é o nome que veio do Google
	for _, candidato := range candidatosNomeUsuario(nomeGoogle, u.Email) {
		if problemaNomeUsuario(candidato) != "" {
			continue
		}
		emUso, err := s.repo.NomeUsuarioEmUso(ctx, candidato)
		if err != nil {
			return "", err
		}
		if !emUso {
			return candidato, nil
		}
	}
	return "", nil
}

// NomeUsuarioDisponivel responde à checagem que o site faz enquanto a pessoa digita.
func (s *Service) NomeUsuarioDisponivel(ctx context.Context, a ator.Ator, valor string) (Disponibilidade, error) {
	_, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return Disponibilidade{}, err
	}
	if !ok {
		return Disponibilidade{}, errUsuarioNaoEncontrado
	}
	if motivo := problemaNomeUsuario(valor); motivo != "" {
		return Disponibilidade{Motivo: motivo}, nil
	}
	emUso, err := s.repo.NomeUsuarioEmUso(ctx, valor)
	if err != nil {
		return Disponibilidade{}, err
	}
	if emUso {
		return Disponibilidade{Motivo: "emUso"}, nil
	}
	return Disponibilidade{Disponivel: true}, nil
}

// ConcluirPrimeiroAcesso grava o nome de usuário, o nome de exibição e o aceite dos
// documentos vigentes. Só funciona uma vez por conta.
func (s *Service) ConcluirPrimeiroAcesso(ctx context.Context, a ator.Ator, p PrimeiroAcesso) (Conta, error) {
	p.NomeExibicao = strings.TrimSpace(p.NomeExibicao)

	campos := validacao.Erros{}
	validarNomeUsuario(campos, p.NomeUsuario)
	validarNomeExibicao(campos, p.NomeExibicao)
	if !aceitaTodosVigentes(p.Aceites) {
		campos["aceites"] = "obrigatorio"
	}
	if !p.DeclaroIdadeMinima {
		campos["declaroIdadeMinima"] = "obrigatorio"
	}
	if len(campos) > 0 {
		return Conta{}, campos
	}

	agora := s.agora().UTC()
	err := s.repo.ConcluirPrimeiroAcesso(ctx, a.UsuarioID, p.NomeUsuario, p.NomeExibicao, aceitesVigentes(a, agora), agora)
	if err != nil {
		return Conta{}, err
	}
	return s.MinhaConta(ctx, a)
}

// AlterarConta edita o perfil de quem chamou: nome de exibição, nome de usuário e bio, só os
// campos enviados. O nome de usuário só troca 30 dias depois da última escolha (contando a do
// primeiro acesso); mandar o mesmo nome de agora não conta como troca.
func (s *Service) AlterarConta(ctx context.Context, a ator.Ator, alt AlteracaoConta) (Conta, error) {
	// Nome de usuário e termos são escolhidos no primeiro acesso, não aqui.
	u, err := s.contaComPerfil(ctx, a)
	if err != nil {
		return Conta{}, err
	}

	agora := s.agora().UTC()
	campos := validacao.Erros{}
	var m mudancaConta
	if alt.NomeExibicao != nil {
		nome := strings.TrimSpace(*alt.NomeExibicao)
		validarNomeExibicao(campos, nome)
		m.nomeExibicao = &nome
	}
	if alt.NomeUsuario != nil && *alt.NomeUsuario != *u.NomeUsuario {
		validarNomeUsuario(campos, *alt.NomeUsuario)
		definidoEm := u.NomeUsuarioDefinidoEm
		if _, invalido := campos["nomeUsuario"]; !invalido && definidoEm != nil && agora.Before(definidoEm.Add(intervaloTrocaNomeUsuario)) {
			campos["nomeUsuario"] = "trocaNomeUsuarioCedo"
		}
		m.nomeUsuario = alt.NomeUsuario
	}
	if alt.Bio != nil {
		bio := strings.TrimSpace(*alt.Bio)
		switch {
		case utf8.RuneCountInString(bio) > tamanhoMaxBio:
			campos["bio"] = "muitoLongo"
		case strings.ContainsFunc(bio, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}):
			campos["bio"] = "caractereInvalido"
		}
		m.bio = &bio
	}
	if len(campos) > 0 {
		return Conta{}, campos
	}

	if m.nomeExibicao != nil || m.nomeUsuario != nil || m.bio != nil {
		if err := s.repo.AlterarConta(ctx, a.UsuarioID, m, agora); err != nil {
			if errors.Is(err, errTrocaNomeUsuarioCedo) {
				// Outra request trocou o nome entre a leitura e a gravação.
				return Conta{}, validacao.Erros{"nomeUsuario": "trocaNomeUsuarioCedo"}
			}
			return Conta{}, err
		}
	}
	return s.MinhaConta(ctx, a)
}

// ContaPorNomeUsuario acha a conta pelo nome de usuário exato. ok é false se nenhuma conta
// usa esse nome agora.
func (s *Service) ContaPorNomeUsuario(ctx context.Context, nome string) (u Usuario, ok bool, err error) {
	return s.repo.BuscarPorNomeUsuario(ctx, nome)
}

// Favoritos devolve o top 4 de quem chamou, em ordem.
func (s *Service) Favoritos(ctx context.Context, a ator.Ator) (Favoritos, error) {
	return s.FavoritosDe(ctx, a.UsuarioID)
}

// FavoritosDe é o top 4 de qualquer pessoa. Não confere quem pode ver: é para quem já decidiu
// isso, como o perfil (que só mostra contas ativas).
func (s *Service) FavoritosDe(ctx context.Context, usuarioID uuid.UUID) (Favoritos, error) {
	albuns, err := s.repo.Favoritos(ctx, usuarioID)
	if err != nil {
		return Favoritos{}, err
	}
	f := Favoritos{Albuns: make([]AlbumFavorito, 0, len(albuns))}
	for _, al := range albuns {
		f.Albuns = append(f.Albuns, albumFavorito(al))
	}
	return f, nil
}

// SalvarFavoritos troca o top 4 inteiro de quem chamou pela lista enviada, na ordem dela.
// Lista vazia limpa o top 4. Os álbuns sem cópia local são copiados do MusicBrainz antes.
func (s *Service) SalvarFavoritos(ctx context.Context, a ator.Ator, n NovosFavoritos) (Favoritos, error) {
	switch {
	case n.Albuns == nil:
		return Favoritos{}, validacao.Erros{"albuns": "obrigatorio"}
	case len(n.Albuns) > maxFavoritos:
		return Favoritos{}, validacao.Erros{"albuns": "favoritosDemais"}
	}
	for i, mbid := range n.Albuns {
		if mbid == uuid.Nil {
			return Favoritos{}, validacao.Erros{"albuns": "obrigatorio"}
		}
		if slices.Contains(n.Albuns[:i], mbid) {
			return Favoritos{}, validacao.Erros{"albuns": "favoritoRepetido"}
		}
	}

	ids := make([]uuid.UUID, 0, len(n.Albuns))
	f := Favoritos{Albuns: make([]AlbumFavorito, 0, len(n.Albuns))}
	for _, mbid := range n.Albuns {
		al, err := s.albuns.Garantir(ctx, mbid.String())
		if err != nil {
			return Favoritos{}, err
		}
		// Dois MBIDs diferentes podem cair na mesma cópia quando o MusicBrainz mesclou os
		// álbuns: o MBID antigo passa a responder com o álbum novo.
		if slices.Contains(ids, al.ID) {
			return Favoritos{}, validacao.Erros{"albuns": "favoritoRepetido"}
		}
		ids = append(ids, al.ID)
		f.Albuns = append(f.Albuns, albumFavorito(AlbumDoTop{
			MBID: al.MBID, Titulo: al.Titulo, Credito: al.Credito, Ano: al.Ano,
			TemCapa: al.TemCapa, CapaVersao: al.CapaVersao,
		}))
	}
	if err := s.repo.SubstituirFavoritos(ctx, a.UsuarioID, ids); err != nil {
		return Favoritos{}, err
	}
	return f, nil
}

func albumFavorito(a AlbumDoTop) AlbumFavorito {
	return AlbumFavorito{
		MBID: a.MBID, Titulo: a.Titulo, Credito: a.Credito, Ano: a.Ano,
		CapaURL: catalogo.CapaURL(a.MBID, a.TemCapa, a.CapaVersao),
	}
}

// ExcluirConta agenda a exclusão da conta de quem chamou para daqui a 7 dias e derruba todas
// as sessões. A pessoa confirma digitando o próprio nome de usuário. Termos pendentes não
// bloqueiam: excluir a conta é um direito que não depende de aceitar termos novos.
func (s *Service) ExcluirConta(ctx context.Context, a ator.Ator, e ExclusaoConta) error {
	u, err := s.contaComPerfil(ctx, a)
	if err != nil {
		return err
	}
	switch confirmacao := strings.TrimSpace(e.Confirmacao); {
	case confirmacao == "":
		return validacao.Erros{"confirmacao": "obrigatorio"}
	case confirmacao != *u.NomeUsuario:
		return validacao.Erros{"confirmacao": "confirmacaoIncorreta"}
	}
	agora := s.agora().UTC()
	return s.repo.AgendarExclusao(ctx, u.ID, agora.Add(carenciaExclusao), agora)
}

// ApagarContasVencidas apaga de verdade as contas cuja carência acabou, com tudo o que é delas
// (escutas, top 4, sessões, aceites). Roda na rotina de limpeza, sem ninguém chamando.
func (s *Service) ApagarContasVencidas(ctx context.Context) (int64, error) {
	return s.repo.ApagarContasVencidas(ctx, s.agora().UTC())
}

// Exportar junta tudo o que a Sonora guarda de quem chamou, menos os segredos de sessão.
// Termos pendentes não bloqueiam, como na exclusão.
func (s *Service) Exportar(ctx context.Context, a ator.Ator) (Exportacao, error) {
	u, err := s.contaComPerfil(ctx, a)
	if err != nil {
		return Exportacao{}, err
	}
	identidades, err := s.repo.Identidades(ctx, u.ID)
	if err != nil {
		return Exportacao{}, err
	}
	sessoes, err := s.repo.Sessoes(ctx, u.ID)
	if err != nil {
		return Exportacao{}, err
	}
	aceites, err := s.repo.Aceites(ctx, u.ID)
	if err != nil {
		return Exportacao{}, err
	}
	favoritos, err := s.FavoritosDe(ctx, u.ID)
	if err != nil {
		return Exportacao{}, err
	}
	todas, err := s.escutas.TodasDe(ctx, u.ID)
	if err != nil {
		return Exportacao{}, err
	}

	x := Exportacao{
		ExportadoEm: s.agora().UTC(),
		Conta: ContaExportada{
			ID: u.ID, Email: u.Email, NomeExibicao: u.NomeExibicao, NomeUsuario: *u.NomeUsuario,
			Bio: u.Bio, CriadoEm: u.CriadoEm.UTC(),
		},
		Identidades: make([]IdentidadeExportada, 0, len(identidades)),
		Sessoes:     make([]SessaoExportada, 0, len(sessoes)),
		Aceites:     make([]AceiteExportado, 0, len(aceites)),
		Favoritos:   favoritos.Albuns,
		Escutas:     todas,
	}
	if u.NomeUsuarioDefinidoEm != nil {
		definidoEm := u.NomeUsuarioDefinidoEm.UTC()
		x.Conta.NomeUsuarioDefinidoEm = &definidoEm
	}
	for _, idt := range identidades {
		x.Identidades = append(x.Identidades, IdentidadeExportada{Provedor: idt.Provedor, Sub: idt.Sub, Email: idt.Email, CriadoEm: idt.CriadoEm.UTC()})
	}
	for _, se := range sessoes {
		se.CriadoEm, se.UltimoUsoEm, se.ExpiraEm = se.CriadoEm.UTC(), se.UltimoUsoEm.UTC(), se.ExpiraEm.UTC()
		if se.RevogadaEm != nil {
			revogadaEm := se.RevogadaEm.UTC()
			se.RevogadaEm = &revogadaEm
		}
		x.Sessoes = append(x.Sessoes, se)
	}
	for _, ac := range aceites {
		x.Aceites = append(x.Aceites, AceiteExportado{Documento: ac.Documento, Versao: ac.Versao, AceitoEm: ac.AceitoEm.UTC()})
	}
	return x, nil
}

// contaComPerfil acha a conta de quem chamou e exige o primeiro acesso concluído.
func (s *Service) contaComPerfil(ctx context.Context, a ator.Ator) (Usuario, error) {
	u, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return Usuario{}, err
	}
	if !ok {
		return Usuario{}, errUsuarioNaoEncontrado
	}
	if u.PrimeiroAcessoPendente() {
		return Usuario{}, errPrimeiroAcessoPendente
	}
	return u, nil
}

// validarNomeUsuario confere o formato e a lista de reservados (não se está em uso).
func validarNomeUsuario(campos validacao.Erros, nome string) {
	switch problema := problemaNomeUsuario(nome); {
	case nome == "":
		campos["nomeUsuario"] = "obrigatorio"
	case problema == "invalido":
		campos["nomeUsuario"] = "nomeUsuarioInvalido"
	case problema == "reservado":
		campos["nomeUsuario"] = "reservado"
	}
}

// validarNomeExibicao confere o nome já sem os espaços das pontas.
func validarNomeExibicao(campos validacao.Erros, nome string) {
	switch n := utf8.RuneCountInString(nome); {
	case n == 0:
		campos["nomeExibicao"] = "obrigatorio"
	case n > tamanhoMaxNomeExibicao:
		campos["nomeExibicao"] = "muitoLongo"
	case strings.ContainsFunc(nome, unicode.IsControl):
		// Quebra de linha, tab e afins não cabem num nome de uma linha só, e o caractere
		// nulo nem é aceito pelo Postgres.
		campos["nomeExibicao"] = "caractereInvalido"
	}
}

// AceitarTermos registra o aceite das versões vigentes que a pessoa mandou. Versão que não
// é a vigente é recusada: aceitar um texto que não está mais publicado não vale nada.
func (s *Service) AceitarTermos(ctx context.Context, a ator.Ator, aceites []Aceite) error {
	if len(aceites) == 0 {
		return validacao.Erros{"aceites": "obrigatorio"}
	}
	agora := s.agora().UTC()
	registros := make([]AceiteTermo, 0, len(aceites))
	for _, ac := range aceites {
		if !slices.Contains(versoesVigentes, ac) {
			return validacao.Erros{"aceites": "obrigatorio"}
		}
		registros = append(registros, AceiteTermo{UsuarioID: a.UsuarioID, Documento: ac.Documento, Versao: ac.Versao, AceitoEm: agora})
	}
	return s.repo.RegistrarAceites(ctx, registros)
}

// ConferirCadastro diz se a pessoa já pode usar o resto do site: devolve
// errPrimeiroAcessoPendente enquanto ela não escolheu o nome de usuário e errTermosPendentes
// enquanto não aceitou a versão vigente de algum documento.
func (s *Service) ConferirCadastro(ctx context.Context, a ator.Ator) error {
	u, ok, err := s.repo.BuscarPorID(ctx, a.UsuarioID)
	if err != nil {
		return err
	}
	if !ok {
		return errUsuarioNaoEncontrado
	}
	if u.PrimeiroAcessoPendente() {
		return errPrimeiroAcessoPendente
	}
	aceites, err := s.repo.Aceites(ctx, u.ID)
	if err != nil {
		return err
	}
	if len(termosPendentes(aceites)) > 0 {
		return errTermosPendentes
	}
	return nil
}

// termosPendentes lista os documentos cuja versão vigente a pessoa ainda não aceitou.
func termosPendentes(aceites []AceiteTermo) []Aceite {
	pendentes := []Aceite{}
	for _, v := range versoesVigentes {
		aceito := slices.ContainsFunc(aceites, func(ac AceiteTermo) bool {
			return ac.Documento == v.Documento && ac.Versao == v.Versao
		})
		if !aceito {
			pendentes = append(pendentes, v)
		}
	}
	return pendentes
}

// aceitaTodosVigentes diz se a lista cobre a versão vigente de todos os documentos.
func aceitaTodosVigentes(aceites []Aceite) bool {
	for _, v := range versoesVigentes {
		if !slices.Contains(aceites, v) {
			return false
		}
	}
	return true
}

func aceitesVigentes(a ator.Ator, agora time.Time) []AceiteTermo {
	registros := make([]AceiteTermo, 0, len(versoesVigentes))
	for _, v := range versoesVigentes {
		registros = append(registros, AceiteTermo{UsuarioID: a.UsuarioID, Documento: v.Documento, Versao: v.Versao, AceitoEm: agora})
	}
	return registros
}

// nomeExibicaoInicial usa o nome do Google cortado no limite. Sem nome, usa o que vem antes
// do @ do e-mail.
func nomeExibicaoInicial(nome, email string) string {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		nome, _, _ = strings.Cut(email, "@")
	}
	if r := []rune(nome); len(r) > tamanhoMaxNomeExibicao {
		nome = strings.TrimSpace(string(r[:tamanhoMaxNomeExibicao]))
	}
	return nome
}
