# Plano: escritas condicionais, documentação no esquema e referências que só avisam

> Status: **aprovado** em 2026-11-28 (por delegação). Spec: [escritas-e-esquema.spec.md](escritas-e-esquema.spec.md).

## Abordagem e decisões

- D-1: `Request.Expect *int` (nil = sem conferência). `update` e `delete` comparam a quantidade
  selecionada antes de alterar e devolvem `ops.Error{Code: CodeConflict}`; como as escritas rodam
  numa cópia, nada é gravado. CLI `--expect` (o padrão -1 significa ausente); MCP `expect`
  (inteiro opcional).
- D-2: `%agentrec_doc` vira `Schema.FieldDocs` e `Schema.ValueDocs[campo][valor]`; avisos de
  campo desconhecido e valor fora do enum saem de `Compile` como `Issue` de aviso (o `describe` e
  o `validate` já mostram issues de descritor).
- D-3: A dica de `%sort` fica no `describeSet`, entre as linhas extras, citando o primeiro campo
  de data em ordem de exibição.
- D-4: `ExtRef.Warn bool`; `validateExtRefs` marca a issue como aviso quando `Warn`. Como
  avisos não bloqueiam escritas, nada muda em `ops`.

- D-5: Correções da revisão (2026-11-28): na CLI, `--expect` é repassado sempre que a flag é
  usada (`Changed`), e um valor negativo é recusado em vez de ignorado; no MCP, `expect` aceita
  `null`; o `describe` mostra só valores documentados que estão no enum; continuação no texto do
  `%agentrec_doc` vira espaço e documentação duplicada é aviso; aviso de referência com valor
  repetido aponta a linha de cada ocorrência.

## Ordem de construção

1. `expect` em ops, CLI e MCP.
2. `%agentrec_doc` e a dica de `%sort` no `describe`.
3. `warn` em `%agentrec_ref`.
4. Docs, changelog, revisão e arquivamento.
