---
title: Desenvolvimento
description: Estrutura do código, testes, benchmark e release.
---

# Desenvolvimento

## Estrutura

| Pacote | Responsabilidade |
|---|---|
| `cmd/agentrec` | Ponto de entrada. |
| `internal/rec` | Parser sem perdas e escrita canônica. |
| `internal/schema` | Descritores, tipos e validação. |
| `internal/query` | Condições, filtro e ordenação. |
| `internal/agent` | Proveniência, expiração e substituição. |
| `internal/ops` | As 7 operações. Escritas trabalham numa cópia e só a aproveitam se não surgir erro novo. |
| `internal/render` | Saídas recview, rec e json. |
| `internal/store` | Leitura, trava, verificação de conflito e gravação atômica. |
| `internal/cli` | CLI (Cobra). |
| `internal/mcp` | Servidor MCP (go-sdk oficial, stdio). |

## Testes

```sh
go test ./...                                                     # tudo
go test ./internal/rec -run '^$' -fuzz FuzzRoundTrip -fuzztime 60s  # fuzzing do parser
go test ./internal/ops -run '^$' -bench 10k -benchmem             # desempenho com 10 mil registros
AGENTREC_BIN=dist/.../agentrec go test ./internal/cli             # testes de ponta a ponta com um binário pronto
```

Com o GNU recutils instalado (`apt install recutils` ou `brew install recutils`), os testes de
compatibilidade baixam a suíte de exemplos do GNU 1.9 e comparam o resultado com o `recfix` e o
`recsel`. Os arquivos são GPL e por isso não ficam no repositório. Sem `recfix` ou sem rede,
esses testes são pulados.

## Benchmark com LLMs

`benchmark/` (Python + uv) mede tokens e acerto de leitura e edição em vários formatos e no
servidor MCP real:

```sh
cd benchmark
uv run python -m bench.run_phase0                    # tokens e diffs, offline
uv run python -m bench.run_phase1 --estimate         # custo antes de rodar
uv run python -m bench.run_phase2 --backend mcp      # agentrec MCP (precisa de OPENAI_API_KEY)
```

A chave é lida de `OPENAI_API_KEY` ou de um `.env` na raiz; o `.env` não vai para o git. Rode
`--backend mcp` a cada mudança em `internal/mcp`, porque as descrições das ferramentas afetam o
acerto e o custo. O critério é acerto de 100% e tokens até 25% acima do protótipo.

## Release

`goreleaser build --snapshot --clean` gera binários estáticos para linux, darwin e windows ×
amd64 e arm64. O CI (`.github/workflows/ci.yml`) roda vet, testes e fuzzing nos 3 sistemas e
gera os snapshots.
