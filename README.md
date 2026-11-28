# agentrec

Armazenamento em **recfile** (compatível com o GNU recutils) e ferramentas — **CLI** e
**servidor MCP** — para agentes de IA guardarem e consultarem memória, tarefas, glossários e
configuração. O agente nunca edita o arquivo: ele usa operações validadas contra o esquema, e
humanos continuam podendo editar o arquivo à mão e versioná-lo no git.

## Instalar e atualizar

O mesmo comando instala e, rodado de novo, atualiza para a versão mais recente. O script baixa
o binário da última release, confere o checksum e mostra a versão instalada.

Linux e macOS (instala em `~/.local/bin`):

```sh
curl -fsSL https://raw.githubusercontent.com/darley-raffael/agentrec/main/install.sh | sh
```

Windows, no PowerShell (instala em `%LOCALAPPDATA%\Programs\agentrec` e põe a pasta no PATH do
usuário):

```powershell
irm https://raw.githubusercontent.com/darley-raffael/agentrec/main/install.ps1 | iex
```

Depois de instalado, `agentrec upgrade` atualiza para a última release (`--check` só informa,
`--version X` instala uma versão específica).

Variáveis opcionais: `AGENTREC_VERSION=0.1.0` fixa uma versão, `AGENTREC_INSTALL_DIR` muda a
pasta e, no Windows, `AGENTREC_NO_MODIFY_PATH=1` não mexe no PATH. Também dá para instalar com
`go install github.com/darley-raffael/agentrec/cmd/agentrec@latest`. No Windows, o script de
instalação e o `go install` não trocam um executável em uso: feche antes o cliente MCP que roda
`agentrec mcp`. O `agentrec upgrade` funciona com ele aberto. Depois de qualquer atualização,
reinicie os clientes MCP: o servidor já aberto continua na versão antiga e avisa isso nas
respostas.

## Uso

```sh
agentrec describe memoria.rec
agentrec count memoria.rec -w 'Confidence = high'
agentrec insert memoria.rec -t Fact -s Id=f1 -s 'Text=Usuário prefere pt-br' --actor agent:eu
claude mcp add agentrec -- agentrec mcp /caminho/memoria.rec
```

Documentação: [docs/agentrec](docs/agentrec/index.md) —
[formato](docs/agentrec/formato.md), [operações](docs/agentrec/operacoes.md),
[recursos para agentes](docs/agentrec/recursos-de-agente.md),
[desenvolvimento](docs/agentrec/desenvolvimento.md). Mudanças por versão: [CHANGELOG](CHANGELOG.md).
