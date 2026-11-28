# Plano: `%sort` inválido não pode quebrar as leituras

> Status: **aprovado** em 2026-11-28 (por delegação). Spec: [sort-invalido.spec.md](sort-invalido.spec.md).

## Decisões

- D-1: `compileDescriptor` confere cada nome de `%sort` com `rec.ValidFieldName`; um inválido vira
  issue de erro e não entra em `Schema.Sort`. Assim o `query` não o vê (RN-3) sem código extra.
- D-2: Campo de `%sort` desconhecido: aviso emitido depois da inferência (como os de
  `%agentrec_doc`), e o `query` o pula na ordenação padrão.
- D-3: Texto da dica: "no default sort: results come in file order; for the most recent first,
  query with --sort -Campo (MCP sort: "-Campo"); %sort in the schema only sorts ascending".

## Ordem de construção

1. Schema (RN-1, RN-2) e `query` (RN-3).
2. Dica do `describe` (RN-4).
3. Testes, docs, changelog, revisão, arquivamento e release v0.3.1.
