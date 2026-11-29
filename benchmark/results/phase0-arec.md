# Fase 0 — .arec contra .rec

Tokens (o200k_base) e linhas alteradas no diff (5 alterações, 3 inserções, 2 remoções),
nos datasets da fase 0. Variação do .arec em relação ao .rec entre parênteses.

| dataset | tamanho | tokens rec | tokens arec | diff rec | diff arec |
|---|---|---:|---:|---:|---:|
| memoria | P | 524 | 542 (+3%) | 38 | 41 (+3) |
| memoria | M | 2492 | 2558 (+3%) | 49 | 54 (+5) |
| memoria | G | 10523 | 10833 (+3%) | 42 | 45 (+3) |
| tarefas | P | 613 | 635 (+4%) | 51 | 57 (+6) |
| tarefas | M | 2825 | 2909 (+3%) | 44 | 49 (+5) |
| tarefas | G | 11278 | 11632 (+3%) | 42 | 47 (+5) |
| glossario | P | 746 | 757 (+1%) | 31 | 33 (+2) |
| glossario | M | 3698 | 3747 (+1%) | 34 | 37 (+3) |
| glossario | G | 14536 | 14706 (+1%) | 36 | 40 (+4) |
| saida | P | 442 | 446 (+1%) | 43 | 43 (+0) |
| saida | M | 2182 | 2186 (+0%) | 41 | 41 (+0) |
| saida | G | 8692 | 8696 (+0%) | 45 | 45 (+0) |
| config | P | 622 | 640 (+3%) | 42 | 44 (+2) |
| config | M | 3130 | 3196 (+2%) | 68 | 73 (+5) |
| config | G | 12240 | 12454 (+2%) | 60 | 62 (+2) |

Diff maior no .arec: memoria/P, memoria/M, memoria/G, tarefas/P, tarefas/M, tarefas/G, glossario/P, glossario/M, glossario/G, config/P, config/M, config/G

## Arquivos do piloto

| arquivo | tokens | linhas |
|---|---:|---:|
| canais.rec | 912 | 77 |
| canais.arec | 991 | 126 |
| leituras.rec | 5326 | 690 |
| leituras.arec | 5234 | 690 |
| aprendizados.rec | 3745 | 286 |
| aprendizados.arec | 3801 | 367 |
## Leitura (2026-11-29)

- **Alterações de campo:** o diff é idêntico nos dois formatos (conferido separando as 5
  alterações das inserções e remoções).
- **Inserções e remoções:** um registro com lista tem uma linha a mais no `.arec`, o cabeçalho
  do bloco (`Tags:`, seguido das linhas `- item`). Daí os +2 a +6 nos datasets com listas; o
  `saida`, sem listas, empata.
- **Tokens:** +0% a +4% nos datasets; no piloto, `leituras` cai 2% (sem as 12 linhas
  `%type: X real`), `aprendizados` sobe 1,5% e `canais` 9% (listas curtas em bloco).
- O CA-17 ("não aumenta as linhas alteradas no diff") não é atendido à risca: o aumento é o
  custo da decisão "lista sempre em bloco", não ruído de formatação.
