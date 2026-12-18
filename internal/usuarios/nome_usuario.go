package usuarios

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
)

// formatoNomeUsuario: 3 a 20 caracteres, só minúsculas, números, _ e ., começando com letra.
// O nome vai na URL do perfil (/@ana.souza), por isso o alfabeto curto.
var formatoNomeUsuario = regexp.MustCompile(`^[a-z][a-z0-9_.]{2,19}$`)

const tamanhoMaxNomeUsuario = 20

// nomesReservados não podem ser escolhidos: rotas do site (um perfil /@entrar confundiria
// quem lê o link) e nomes que dariam a entender que a conta fala pela Sonora.
var nomesReservados = map[string]bool{
	// rotas do site
	"entrar": true, "primeiro_acesso": true, "diario": true, "adicionar": true, "album": true,
	"albuns": true, "perfil": true, "perfis": true, "conta": true, "minha_conta": true,
	"configuracoes": true, "busca": true, "buscar": true,
	// sistema e equipe
	"admin": true, "administrador": true, "adm": true, "root": true, "sistema": true,
	"sonora": true, "sonora.app": true, "oficial": true, "equipe": true, "time": true,
	"suporte": true, "ajuda": true, "contato": true, "moderador": true, "moderacao": true,
	"api": true, "www": true, "email": true, "noreply": true, "no_reply": true,
	"termos": true, "privacidade": true, "seguranca": true, "status": true, "blog": true,
	"null": true, "undefined": true, "anonimo": true, "usuario": true,
}

// problemaNomeUsuario diz por que o nome não pode ser escolhido, sem olhar o banco:
// "invalido" (fora do formato), "reservado" ou "" (passa).
func problemaNomeUsuario(nome string) string {
	switch {
	case !formatoNomeUsuario.MatchString(nome):
		return "invalido"
	case nomesReservados[nome]:
		return "reservado"
	default:
		return ""
	}
}

// candidatosNomeUsuario lista, em ordem de preferência, nomes para sugerir a partir do
// nome do Google ("Ana Souza" → anasouza, ana.souza, anasouza + 2 dígitos). Quando o nome não
// rende nenhum (vazio, ou só com letras fora do alfabeto latino, como "李明"), usa a parte do
// e-mail antes do @. Os candidatos já respeitam o formato; falta só conferir se estão livres.
func candidatosNomeUsuario(nome, email string) []string {
	if candidatos := candidatosDe(strings.Fields(nome)); len(candidatos) > 0 {
		return candidatos
	}
	local, _, _ := strings.Cut(email, "@")
	return candidatosDe([]string{local})
}

func candidatosDe(brutas []string) []string {
	var palavras []string
	for _, p := range brutas {
		// Palavra que fica vazia depois da limpeza sai, para não gerar "ana..souza".
		if p = soPermitidos(semAcentos(strings.ToLower(p))); p != "" {
			palavras = append(palavras, p)
		}
	}

	junto := ajustarNomeUsuario(strings.Join(palavras, ""))
	if junto == "" {
		return nil
	}
	candidatos := []string{junto}
	if pontuado := ajustarNomeUsuario(strings.Join(palavras, ".")); pontuado != junto {
		candidatos = append(candidatos, pontuado)
	}
	base := junto
	if len(base) > tamanhoMaxNomeUsuario-2 {
		base = strings.TrimRight(base[:tamanhoMaxNomeUsuario-2], "._")
	}
	for range 3 {
		candidatos = append(candidatos, fmt.Sprintf("%s%02d", base, doisDigitos()))
	}
	return candidatos
}

// ajustarNomeUsuario tira o que não pode ficar no começo (só letra abre o nome), corta no
// tamanho máximo, tira pontos e sublinhados soltos no fim e completa com dígitos se ficou
// curto demais. Devolve "" se não sobrou nenhuma letra para começar.
func ajustarNomeUsuario(s string) string {
	s = strings.TrimLeft(s, "0123456789._")
	if len(s) > tamanhoMaxNomeUsuario {
		s = s[:tamanhoMaxNomeUsuario]
	}
	s = strings.TrimRight(s, "._")
	if s == "" {
		return ""
	}
	for len(s) < 3 {
		s += fmt.Sprint(doisDigitos() % 10)
	}
	return s
}

// soPermitidos mantém só os caracteres do formato do nome de usuário.
func soPermitidos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// semAcentos troca as letras acentuadas mais comuns pela letra sem acento ("conceição" →
// "conceicao"), para o nome sugerido aproveitar o nome da pessoa em vez de perder letras.
var semAcentos = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
).Replace

func doisDigitos() int {
	b := make([]byte, 1)
	_, _ = rand.Read(b) // nunca falha: sem entropia, o Go encerra o processo em vez de devolver erro
	return int(b[0]) % 100
}
