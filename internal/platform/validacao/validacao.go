// Package validacao tem o erro de validação que os services devolvem: um código por campo
// com problema, todos de uma vez, para o site marcar o formulário inteiro numa resposta só.
package validacao

import "fmt"

// Erros liga cada campo com problema ao código do problema ("nomeUsuario" → "reservado").
type Erros map[string]string

func (e Erros) Error() string { return fmt.Sprintf("validação: %v", map[string]string(e)) }
