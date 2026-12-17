# Migrações

Arquivos `NNNNN_descricao.sql` com `-- +goose Up` e `-- +goose Down`, rodados por `api migrate up`
como `sonora_owner`. Ficam embutidos no binário, então a imagem não precisa desta pasta.

Nunca edite uma migração já aplicada em algum ambiente: o goose não roda de novo o que já foi
aplicado, e os bancos ficariam diferentes. Corrija sempre com uma migração nova.
