# Changelog

Todas as mudanças relevantes do agentrec. O formato segue
[Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e as versões seguem
[SemVer](https://semver.org/lang/pt-BR/).

## [Não lançado]

### Adicionado

- Operação `aggregate` (CLI e MCP): `count`, `sum`, `avg`, `min` e `max` sobre os registros
  filtrados, com `group_by`, `sort` por coluna do resultado e `limit`.
- Descritor `%agentrec_ref: Campo arquivo.rec [Tipo]`: referência à chave de um tipo em outro
  arquivo, conferida pelo `validate` e pelas escritas.
- `query --expand` (MCP: `expand`): traz os registros referenciados por campos `rec` ou
  `%agentrec_ref`.

### Corrigido

- Chave de tipo numérico comparada pelo valor: `01` e `1` passam a ser a mesma chave na
  validação, no `upsert` e nas referências.

## [0.1.0] - 2026-11-28

Primeira versão.

### Adicionado

- Leitura e escrita de recfiles compatíveis com o GNU recutils, preservando byte a byte o que não
  mudou; esquema e validação pelos descritores do próprio arquivo (`%key`, `%type`, `%mandatory`,
  `%allowed`, `%auto`, `%sort` e outros).
- Operações `describe`, `query`, `count`, `insert`, `update`, `upsert`, `delete` e `validate`, com
  o mesmo comportamento na CLI e no servidor MCP (`agentrec mcp`).
- Filtros `=`, `!=`, `in`, `nin`, `~`/`has`, `word`, `>`, `>=`, `<`, `<=`, `missing` e
  `present`, comparando pelo tipo declarado.
- Saída compacta `recview`, além de `rec` e `json`.
- Recursos para agentes: proveniência automática, expiração e substituição de registros.
- Trava de arquivo e gravação atômica; códigos de saída para erro de uso, conflito e erro interno.
- Binários para linux, macOS e windows (amd64 e arm64).

[Não lançado]: https://github.com/darley-raffael/agentrec/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/darley-raffael/agentrec/releases/tag/v0.1.0
