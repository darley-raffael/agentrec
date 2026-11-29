# agentrec

Armazenamento em arquivos de texto **`.arec`** e ferramentas — **CLI** e **servidor MCP** —
para agentes de IA guardarem e consultarem memória, tarefas, glossários e configuração. O agente
nunca edita o arquivo: ele usa operações validadas contra o esquema, e humanos continuam podendo
editar o arquivo à mão e versioná-lo no git.

```
%agentrec 1
%type Fato
%key Id

%field Id line
%field Texto text required
%field Confianca enum
  values:
    alta
    baixa
%field Tags list line

Id: f1
Texto: Usuário prefere respostas em pt-br
Confianca: alta
Tags:
  - preferencia
@created: 2026-11-29T10:00:00-03:00 agent:suporte
```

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

Nem o agente nem você precisam editar o cabeçalho: `agentrec schema` cria o arquivo e evolui o
esquema (`add-field`, `drop-field`, `rename-field`, `set-type`, `set-doc`, `set-sort`, `derive`).

```sh
agentrec schema init memoria.arec --key Id --field 'Texto text required' --field 'Tags list line'
agentrec describe memoria.arec
agentrec count memoria.arec -w 'Tags has stack'
agentrec insert memoria.arec -s Id=f2 -s 'Texto=Projeto usa Go' -s Tags=stack --actor agent:eu
claude mcp add agentrec -- agentrec mcp /caminho/memoria.arec
```

### Vindo da 0.3 (arquivos `.rec`)

A partir da 0.4 o agentrec usa o formato próprio `.arec` e não lê mais `.rec`. Converta cada
arquivo uma vez com `agentrec import memoria.rec -o memoria.arec` (um recfile com vários tipos
precisa de `--type` para cada um) e revise os avisos que o import mostrar. Depois, aponte o
servidor MCP para o `.arec`. Detalhes em [operações › importar](docs/agentrec/operacoes.md#importar).

Documentação: [docs/agentrec](docs/agentrec/index.md) —
[formato](docs/agentrec/formato.md), [operações](docs/agentrec/operacoes.md),
[recursos para agentes](docs/agentrec/recursos-de-agente.md),
[desenvolvimento](docs/agentrec/desenvolvimento.md). Mudanças por versão: [CHANGELOG](CHANGELOG.md).
