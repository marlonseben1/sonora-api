// Comando openapi3 converte o Swagger 2.0 gerado pelo swag v1 em OpenAPI 3.0, que é o
// formato que o openapi-typescript do site lê. Rodado pelo "make swagger"; sai quando o
// swag v2 (que gera OpenAPI 3 direto) ficar estável.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi2conv"
	"github.com/getkin/kin-openapi/openapi3"
)

const (
	entrada = "tmp/swagger/swagger.json"
	saida   = "docs/swagger/openapi.json"
)

func main() {
	if err := converter(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func converter() error {
	bruto, err := os.ReadFile(entrada)
	if err != nil {
		return fmt.Errorf("ler %s: %w", entrada, err)
	}

	var doc2 openapi2.T
	if err := json.Unmarshal(bruto, &doc2); err != nil {
		return fmt.Errorf("ler Swagger 2.0: %w", err)
	}

	doc3, err := openapi2conv.ToV3(&doc2)
	if err != nil {
		return fmt.Errorf("converter para OpenAPI 3: %w", err)
	}
	// Sem rotas anotadas o conversor deixa paths nulo, o que o OpenAPI 3 não aceita.
	if doc3.Paths == nil {
		doc3.Paths = openapi3.NewPaths()
	}
	// Rotas que devolvem outra coisa além de JSON (a capa, que é JPEG): o Swagger 2.0 tem um só
	// "produces" por rota, e o conversor põe todas as respostas nele; mas as respostas com um
	// objeto (os erros) continuam sendo JSON.
	for _, item := range doc3.Paths.Map() {
		for _, op := range item.Operations() {
			for _, resp := range op.Responses.Map() {
				if resp.Value == nil {
					continue
				}
				for tipo, mt := range resp.Value.Content {
					if tipo != "application/json" && mt.Schema != nil && mt.Schema.Ref != "" {
						resp.Value.Content = openapi3.NewContentWithJSONSchemaRef(mt.Schema)
						break
					}
				}
			}
		}
	}

	convertido, err := json.MarshalIndent(doc3, "", "  ")
	if err != nil {
		return fmt.Errorf("gerar JSON: %w", err)
	}

	if err := os.WriteFile(saida, append(convertido, '\n'), 0o600); err != nil {
		return fmt.Errorf("gravar %s: %w", saida, err)
	}
	return nil
}
