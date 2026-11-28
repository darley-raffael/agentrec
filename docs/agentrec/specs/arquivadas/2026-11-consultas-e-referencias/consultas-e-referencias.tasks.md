# Tarefas: agregações, referências entre arquivos e expansão

> Status: **aprovadas** em 2026-11-28 (por delegação). Spec:
> [consultas-e-referencias.spec.md](consultas-e-referencias.spec.md) · Plano:
> [consultas-e-referencias.plan.md](consultas-e-referencias.plan.md).

## Onde parei
- Última tarefa concluída: 10 (spec fechada e arquivada).
- Próxima ação: spec `listas-e-objetos`.

## Tarefas

### Etapa 1 — chave pelo tipo (commit)
- [x] 1. `KeyNorm` no schema; validação de `%key` e das referências `rec` comparam normalizado;
  busca do `upsert` também (RN-13; D-8)
  - Verificação: CA-13 em `schema` e `ops`.

### Etapa 2 — agregações (commit)
- [x] 2. `ops.Aggregate`: métricas, grupos (lista expande), ordenação, limite, recusas (RN-1 a
  RN-6; D-1 a D-4)
  - Verificação: CA-1 a CA-6 em `ops`.
- [x] 3. Comando `aggregate` na CLI (`--group-by`, `-m`, `--sort`, `--limit`, `--format`)
  - Verificação: passos em `cli_test.go`.
- [x] 4. Ferramenta `aggregate` no MCP
  - Verificação: CA-14 em `server_test.go`, com o mesmo resultado da CLI.

### Etapa 3 — referências (commit)
- [x] 5. `Env.Dir/Load`, `%agentrec_ref` no schema, `schema.ValidateWith`, `ops.Validate` com
  `Env`; CLI e MCP passam `Dir`/`Load` (RN-10 a RN-12; D-5, D-6)
  - Verificação: CA-10 em `ops` e `cli`.
- [x] 6. `expand` em `ops.Query` e na renderização (json, recview, rec), para `rec` e
  `%agentrec_ref` (RN-7 a RN-9; D-7)
  - Verificação: CA-7, CA-8, CA-9 e CA-11.
- [x] 7. `--expand` na CLI e `expand` no MCP
  - Verificação: passos de ponta a ponta.

### Etapa 4 — fechamento (commit)
- [x] 8. Docs (`formato.md`, `operacoes.md`, `index.md`) e `CHANGELOG` (Não lançado)
  - Verificação: exemplos rodados à mão.
- [x] 9. CA-12: arquivo com `%agentrec_ref` passa no `recfix`
  - Verificação: teste GNU (roda onde o recutils está instalado, como no CI).
- [x] 10. Revisão independente contra a spec, correções, rastreabilidade e arquivamento.
