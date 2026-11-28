# Plano: campos derivados por regex e formatos de saída para humanos

> Status: **aprovado** em 2026-11-28 (por delegação). Spec: [derivados-e-formatos.spec.md](derivados-e-formatos.spec.md).

## Abordagem e decisões

- D-1: `Schema.Derived[campo] = {Source, Re}`. `Schema.Values` calcula o derivado a partir de
  `Values(r, Source)`, e `Present` vira "tem algum valor" para derivados. Como filtros, ordenação,
  agregação, `nearest` e renderização já passam por `Values`, o campo funciona em todos eles sem
  código específico.
- D-2: A inferência (`infer`) inclui os derivados como se fossem campos gravados, para que `Kind`,
  `IsList` e o `describe` (valores, "in N of M") funcionem; o tipo explícito vem de
  `%agentrec_type`.
- D-3: Escrita: `checkWritable` recusa o derivado; `validateSet` acusa registro que o grava.
- D-4: Renderização: as colunas padrão continuam vindo dos campos gravados (o derivado só aparece
  projetado). No formato `rec` com projeção, um campo sem linha gravada sai pelos valores
  calculados.
- D-5: `render.Table.Text(width)` e `render.Table.Markdown()`, mais os equivalentes em
  `render.Groups`; `Request.Width` com padrão 40 (o padrão é aplicado na CLI e no MCP, `-1` =
  não informado). Largura em runas.

- D-6: Correções da revisão (2026-11-28): `--unset` de derivado gravado à mão é permitido (era
  um beco sem saída); largura validada para todos os formatos, com mínimo 3; nomes de coluna não
  são cortados; resultado vazio sem colunas; `\` escapado no md; TAB vira espaço; ciclo de
  derivados determinístico e recusando todos os campos; avisos de origem desconhecida, de
  derivado em `%mandatory` e de tipo do derivado; projeção no formato `rec` na ordem pedida.

## Ordem de construção

1. `%agentrec_derive` no schema, `Values`, inferência, escrita e validação.
2. Formatos `table` e `md` para `query` e `aggregate`, com `--width`.
3. Docs, changelog, revisão e arquivamento.
