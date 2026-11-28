# Tarefas: listas declaradas e objetos no JSON

> Status: **aprovadas** em 2026-11-28 (por delegação). Spec:
> [listas-e-objetos.spec.md](listas-e-objetos.spec.md) · Plano:
> [listas-e-objetos.plan.md](listas-e-objetos.plan.md).

## Onde parei
- Última tarefa concluída: 8 (spec fechada e arquivada).
- Próxima ação: revisão do usuário; push e tag v0.2.0.

## Tarefas

### Etapa 1 — listas (commit)
- [x] 1. `schema.Values`/`Present` e troca dos acessos fora de `rec`, sem mudança de
  comportamento (D-2)
  - Verificação: suíte atual passa sem alterar testes.
- [x] 2. `%agentrec_list: Campo`: JSON sempre array; `describe` mostra lista (RN-1)
  - Verificação: CA-1.
- [x] 3. Estilo numa linha, leitura: divisão, vazio = lista vazia, repetidos somados, validação
  por item (RN-2, RN-3, RN-5; D-5)
  - Verificação: CA-2 (filtro e agregação), CA-3, CA-4 (leitura).
- [x] 4. Estilo numa linha, escrita: `insert`, `set`, `append`, `upsert`; item com separador
  recusado; lista vazia (RN-2 a RN-5; D-1, D-3)
  - Verificação: CA-2 (escrita), CA-4 (escrita), CA-5, CA-6.

### Etapa 2 — objetos (commit)
- [x] 5. `%agentrec_nested` no JSON (aninhamento por prefixo, chave `_`) e no `describe` (RN-6
  a RN-8; D-4)
  - Verificação: CA-7, CA-8.

### Etapa 3 — fechamento (commit)
- [x] 6. Docs (`formato.md`, `operacoes.md`, `recursos-de-agente.md`) e `CHANGELOG`
- [x] 7. CA-9: `recfix` aceita o arquivo
- [x] 8. Revisão independente, correções, rastreabilidade e arquivamento
