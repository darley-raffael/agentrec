# `%sort` inválido não pode quebrar as leituras

> Status: **aprovada** em 2026-11-28 (issue #12; decisões delegadas ao agente).

## Contexto e objetivo

Com `%sort: -data` (tentativa de ordem descendente), o `validate` não acusa nada, mas todo
`query` no arquivo falha com `unknown sort field "-data"`, mesmo sem pedir ordenação. O GNU
`recfix` recusa o arquivo (`value for %sort[0] is not a list of field names`): o `%sort` do
recutils só ordena de forma ascendente. A dica de ordenação do `describe` (v0.3.0), "use sort
-data", provavelmente induziu o erro, porque não diz que `-data` é parâmetro da consulta.

Objetivo: acusar o problema onde ele está (no esquema), não quebrar as leituras e deixar a dica
inequívoca.

## Regras de negócio

- RN-1: Um valor de `%sort` que não é nome de campo válido (por exemplo `-data`) é erro de esquema
  no `validate`, com a explicação: o `%sort` só ordena de forma ascendente, e a ordem descendente
  se pede na consulta (`--sort -data`; no MCP, `sort: "-data"`).
- RN-2: Um campo de `%sort` que não existe no tipo é aviso no `validate` (o GNU aceita).
- RN-3: Na ordenação padrão do `query`, entradas de `%sort` inválidas ou desconhecidas são
  ignoradas: a consulta funciona como se elas não estivessem lá. Um `--sort` explícito com campo
  desconhecido continua sendo recusado.
- RN-4: A dica do `describe` deixa claro que a ordenação descendente é um parâmetro da consulta e
  que o `%sort` só ordena de forma ascendente.

## Casos de borda

- `+data`, `data-x`: erro "não é nome de campo", sem a dica de ordem descendente.
- O erro aponta a linha do `%sort`.
- `%sort` misto (`nada data`): ordena por `data`; o `describe` mostra só `data`.
- Vírgulas em listas de campos (`%sort: data,chave`, `%mandatory: a, b`) e um segundo `%sort`:
  aviso, porque o GNU recusa.

## Critérios de aceite

- CA-1 (RN-1): `%sort: -data` dá erro no `validate`, citando `--sort -data`.
- CA-2 (RN-2): `%sort: nada` dá aviso no `validate`.
- CA-3 (RN-3): com `%sort: -data`, `query -w 'status = x'` funciona (ordem do arquivo); com
  `%sort: nada data`, o `query` ordena por `data`; `--sort nada` continua recusado.
- CA-4 (RN-4): a dica do `describe` cita `--sort -data` e diz que o `%sort` é ascendente.

## Fora do escopo

- Aceitar `-campo` no `%sort` como extensão (deixaria o arquivo inválido para o GNU).

## Perguntas em aberto

Nenhuma.

## Rastreabilidade

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `internal/ops/docs_test.go` › `TestInvalidSort`, `TestInvalidSortReviewFixes` (linha, `+data`, `data-x`) |
| RN-2 | CA-2 | `TestInvalidSort`; `TestInvalidSortReviewFixes` (`describe` coerente) |
| RN-3 | CA-3 | `TestInvalidSort` (ordem do arquivo com 3 registros, misto ordena por `data`, `--sort nada` recusado, escrita não bloqueada) |
| RN-4 | CA-4 | `TestSortHint` |
