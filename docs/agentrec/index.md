---
title: agentrec
description: Armazenamento em arquivos .arec e ferramentas (CLI e MCP) para agentes de IA.
---

# agentrec

O agentrec guarda dados estruturados de agentes de IA em arquivos de texto `.arec`, legíveis por
humanos e versionáveis no git: um tipo de registro por arquivo, o esquema no topo e um registro
por bloco. O formato se inspira no recfile do
[GNU recutils](https://www.gnu.org/software/recutils/), mas não é compatível com ele desde a
0.4. O agente não lê nem edita o arquivo diretamente: ele usa operações (`describe`, `query`,
`count`, `aggregate`, `insert`, `update`, `upsert`, `delete`, `validate` e as de esquema, em
`schema`), pela linha de comando ou por um servidor MCP.

Usos típicos: memória de agentes (fatos, decisões, preferências), tarefas e specs, glossários e
catálogos, saídas estruturadas e configuração editada a quatro mãos por humanos e agentes.

## Por que existe

O benchmark do projeto mostrou que deixar o modelo ler o arquivo no contexto é caro e falha
justamente nas perguntas mais comuns:

| | Arquivo no contexto (JSON) | agentrec via MCP |
|---|---:|---:|
| Contagens e filtros (gpt-4.1) | 7% de acerto | 100% |
| Edições em vários registros (gpt-4.1) | 50% | 100% |
| Tokens por edição (gpt-4.1) | ~12.300 | ~1.900 |

Os detalhes estão em [`benchmark/results`](../../benchmark/results/) e no anexo
[validacao-benchmark.md](specs/arquivadas/2026-11-agentrec-mvp/anexos/validacao-benchmark.md).

## Páginas

- [Formato](formato.md): o arquivo, o esquema, os tipos e o que o agentrec valida.
- [Operações](operacoes.md): CLI, servidor MCP, filtros e saída compacta (recview).
- [Recursos para agentes](recursos-de-agente.md): proveniência, expiração, substituição e
  referências entre arquivos.
- [Desenvolvimento](desenvolvimento.md): testes, benchmark e release.

## Histórico

- MVP: spec, plano e tarefas arquivados em
  [`specs/arquivadas/2026-11-agentrec-mvp`](specs/arquivadas/2026-11-agentrec-mvp/agentrec-mvp.spec.md).
- Operadores `in`, `nin`, `>=`, `<=` e operação `upsert`, para substituir o protótipo `.kv` de um
  projeto real: [`specs/arquivadas/2026-11-operadores-e-upsert`](specs/arquivadas/2026-11-operadores-e-upsert/operadores-e-upsert.spec.md).
- Agregações, referências entre arquivos e `expand`:
  [`specs/arquivadas/2026-11-consultas-e-referencias`](specs/arquivadas/2026-11-consultas-e-referencias/consultas-e-referencias.spec.md).
- Listas declaradas e objetos no JSON:
  [`specs/arquivadas/2026-11-listas-e-objetos`](specs/arquivadas/2026-11-listas-e-objetos/listas-e-objetos.spec.md).
- Ajustes do piloto (itens pelo separador, recview, `--nearest`):
  [`specs/arquivadas/2026-11-ajustes-do-piloto`](specs/arquivadas/2026-11-ajustes-do-piloto/ajustes-do-piloto.spec.md).
- `--expect`, `%agentrec_doc`, dica de `%sort` e referências que só avisam:
  [`specs/arquivadas/2026-11-escritas-e-esquema`](specs/arquivadas/2026-11-escritas-e-esquema/escritas-e-esquema.spec.md).
- Campos derivados e formatos `table`/`md`:
  [`specs/arquivadas/2026-11-derivados-e-formatos`](specs/arquivadas/2026-11-derivados-e-formatos/derivados-e-formatos.spec.md).
- `agentrec import` e `agentrec upgrade`:
  [`specs/arquivadas/2026-11-import-e-upgrade`](specs/arquivadas/2026-11-import-e-upgrade/import-e-upgrade.spec.md).
- `%sort` inválido (#12):
  [`specs/arquivadas/2026-11-sort-invalido`](specs/arquivadas/2026-11-sort-invalido/sort-invalido.spec.md).
- Formato próprio `.arec`, no lugar do superset de recfile (0.4):
  [`specs/arquivadas/2026-11-formato-proprio`](specs/arquivadas/2026-11-formato-proprio/formato-proprio.spec.md).
- `agentrec schema` (criar o arquivo e evoluir o esquema por comando, #13):
  [`specs/arquivadas/2026-11-esquema-por-comando`](specs/arquivadas/2026-11-esquema-por-comando/esquema-por-comando.spec.md).
  Mudanças futuras de regra começam como uma spec nova em `specs/` e atualizam estas páginas ao
  serem fechadas.
