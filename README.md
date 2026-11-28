# agentrec

Armazenamento em **recfile** (compatível com o GNU recutils) e ferramentas — **CLI** e
**servidor MCP** — para agentes de IA guardarem e consultarem memória, tarefas, glossários e
configuração. O agente nunca edita o arquivo: ele usa operações validadas contra o esquema, e
humanos continuam podendo editar o arquivo à mão e versioná-lo no git.

```sh
go install github.com/darley-raffael/agentrec/cmd/agentrec@latest   # ou baixe o binário em Releases

agentrec describe memoria.rec
agentrec count memoria.rec -w 'Confidence = high'
agentrec insert memoria.rec -t Fact -s Id=f1 -s 'Text=Usuário prefere pt-br' --actor agent:eu
claude mcp add agentrec -- agentrec mcp /caminho/memoria.rec
```

Documentação: [docs/agentrec](docs/agentrec/index.md) —
[formato](docs/agentrec/formato.md), [operações](docs/agentrec/operacoes.md),
[recursos para agentes](docs/agentrec/recursos-de-agente.md),
[desenvolvimento](docs/agentrec/desenvolvimento.md). Mudanças por versão: [CHANGELOG](CHANGELOG.md).
