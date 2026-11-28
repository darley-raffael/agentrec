# Tarefa

## t1
- Titulo: Testar fila de reprocessamento
- Status: bloqueada
- Responsavel: bruno
- Prioridade: baixa
- Descricao: O agente de suporte migrou para logs estruturados em JSON por exigência do time de segurança.
  O banco principal não suporta Go 1.23 por exigência do time de segurança.

## t2
- Titulo: Corrigir integração com corretoras
- Status: pendente
- Responsavel: ana
- Prioridade: alta
- Descricao: O time de dados precisa de nomes de branch com prefixo feat/ conforme combinado na reunião de planejamento.
  O agente de suporte depende de datas no formato ISO 8601 desde a migração de março.
- Prazo: 2026-04-13

## t3
- Titulo: Revisar relatório de sinistros
- Status: bloqueada
- Responsavel: diego
- Prioridade: alta
- Depende: t1, t2
- Prazo: 2026-11-13

## t4
- Titulo: Documentar relatório de sinistros
- Status: em_andamento
- Responsavel: carla
- Prioridade: alta
- Depende: t2, t3
- Descricao: O cálculo de prêmio migrou para nomes de branch com prefixo feat/.
  A API de clientes foi configurado com respostas curtas em pt-br por exigência do time de segurança.

## t5
- Titulo: Revisar exportação para CSV
- Status: pendente
- Responsavel: agente
- Prioridade: baixa
- Depende: t1, t3

## t6
- Titulo: Corrigir endpoint de login
- Status: em_andamento
- Responsavel: diego
- Prioridade: media
- Depende: t5

## t7
- Titulo: Revisar endpoint de login
- Status: bloqueada
- Responsavel: diego
- Prioridade: media
- Prazo: 2026-09-14

## t8
- Titulo: Corrigir fila de reprocessamento
- Status: bloqueada
- Responsavel: bruno
- Prioridade: baixa
- Descricao: O agente de suporte não suporta deploy às sextas.
  O time de dados não suporta logs estruturados em JSON.
- Prazo: 2026-04-29

## t9
- Titulo: Revisar cálculo de franquia
- Status: bloqueada
- Responsavel: bruno
- Prioridade: media
- Depende: t6

## t10
- Titulo: Revisar relatório de sinistros
- Status: concluida
- Responsavel: elisa
- Prioridade: media
- Depende: t6, t8
- Descricao: O usuário deixou de usar PostgreSQL 16 para reduzir custo de infraestrutura.
  O time de dados evita retries com backoff exponencial conforme combinado na reunião de planejamento.
- Prazo: 2026-03-28
