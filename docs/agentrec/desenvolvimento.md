---
title: Desenvolvimento
description: Estrutura do código, testes, benchmark e release.
---

# Desenvolvimento

## Estrutura

| Pacote | Responsabilidade |
|---|---|
| `cmd/agentrec` | Ponto de entrada. |
| `internal/arec` | Parser sem perdas do `.arec` e escrita canônica. Não conhece o esquema. |
| `internal/schema` | Cabeçalho (`%field` e propriedades), tipos e validação. |
| `internal/query` | Condições, filtro e ordenação. |
| `internal/agent` | Proveniência, expiração e substituição. |
| `internal/ops` | As 9 operações. Escritas trabalham numa cópia e só a aproveitam se não surgir erro novo. |
| `internal/render` | Saídas recview, rec, json, table e md. |
| `internal/importer` | `agentrec import`: CSV, JSON, JSONL e recfile para `.arec`. |
| `internal/legacy` | Leitor do recfile do agentrec 0.3 (parser e descritores), usado só pelo import. |
| `internal/store` | Leitura, trava, verificação de conflito e gravação atômica. |
| `internal/cli` | CLI (Cobra). |
| `internal/mcp` | Servidor MCP (go-sdk oficial, stdio). |

## Testes

```sh
go test ./...                                                     # tudo
go test ./internal/arec -run '^$' -fuzz FuzzRoundTrip -fuzztime 60s # fuzzing do parser
go test ./internal/arec -run '^$' -fuzz FuzzValue -fuzztime 60s     # valores que voltam iguais
go test ./internal/ops -run '^$' -bench 10k -benchmem             # desempenho com 10 mil registros
AGENTREC_BIN=dist/.../agentrec go test ./internal/cli             # testes de ponta a ponta com um binário pronto
```

Desde a 0.4 não há testes contra o GNU recutils: o formato é próprio. Os `.rec` em
`testdata/rec/` servem só de entrada para o `import`.

## Benchmark com LLMs

`benchmark/` (Python + uv) mede tokens e acerto de leitura e edição em vários formatos e no
servidor MCP real:

```sh
cd benchmark
uv run python -m bench.run_phase0                    # tokens e diffs, offline
uv run python -m bench.run_arec [arquivos...]        # .arec contra .rec (tokens e diffs)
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

As versões seguem [SemVer](https://semver.org/lang/pt-BR/). Enquanto a versão for `0.x`, um
recurso novo sobe o número do meio (`0.1.0` → `0.2.0`) e uma correção sobe o último
(`0.2.0` → `0.2.1`); uma mudança incompatível também sobe o do meio e fica marcada no changelog.

Para publicar uma versão:

1. Mover as entradas de "Não lançado" do [CHANGELOG](../../CHANGELOG.md) para a versão nova, com
   a data.
2. Criar e enviar a tag: `git tag -a v0.2.0 -m v0.2.0 && git push origin v0.2.0`.
3. O workflow `.github/workflows/release.yml` roda os testes e publica a release no GitHub com
   os binários e o `checksums.txt`.

Os scripts `install.sh` e `install.ps1`, na raiz, baixam a release mais recente (ou
`AGENTREC_VERSION`) a partir dos nomes que o goreleaser gera (`agentrec_<versão>_<os>_<arch>`) e
conferem o `checksums.txt`. Se o `name_template` dos arquivos mudar, os scripts mudam junto.

`agentrec version` mostra a versão gravada pelo goreleaser ou, num `go install ...@v0.2.0`, a
versão do módulo; um build local mostra `dev`.
