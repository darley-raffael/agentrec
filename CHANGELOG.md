# Changelog

Todas as mudanças relevantes do agentrec. O formato segue
[Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e as versões seguem
[SemVer](https://semver.org/lang/pt-BR/).

## [Não lançado]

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
