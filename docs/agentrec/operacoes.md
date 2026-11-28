---
title: Operações
description: CLI, servidor MCP, filtros e a saída compacta recview.
---

# Operações

As sete operações existem na CLI e no servidor MCP, com o mesmo comportamento: as duas
interfaces chamam o mesmo código (`internal/ops`).

| Operação | O que faz |
|---|---|
| `describe` | Resume os tipos: campos, tipos, obrigatoriedade, valores permitidos e `%doc`. É curto de propósito (cerca de 170 tokens para 7 campos) para ir no início da sessão do agente. |
| `query` | Lista registros que satisfazem as condições, com projeção de campos, ordenação e limite (padrão: 100). |
| `count` | Só a quantidade de registros. Use em toda pergunta do tipo "quantos". |
| `insert` | Cria um registro, convertendo os valores para os tipos declarados. |
| `update` | `set` substitui valores (`null`/`--unset` remove o campo); `append` acrescenta a uma lista e a cria se não existir. Usar os dois no mesmo campo é recusado. |
| `delete` | Remove registros. |
| `validate` | Confere o arquivo inteiro, inclusive o que foi editado à mão, e lista os problemas com a linha. |

`update` e `delete` exigem ao menos uma condição. Quando o arquivo tem mais de um tipo, as
operações exigem o tipo.

## Condições

As condições combinam com E.

| Operador (MCP) | CLI | Significado |
|---|---|---|
| `eq` / `ne` | `=` / `!=` | Igual / diferente, comparando pelo tipo declarado (número como número, data como data). Em listas: contém / não contém o item. |
| `contains` | `~` ou `has` | Em texto: substring, sem diferenciar maiúsculas. Em listas: o item inteiro. |
| `word` | `word` | Palavra inteira (`CI` não casa com "exigência"). |
| `gt` / `lt` | `>` / `<` | Maior / menor, pelo tipo. |
| `missing` / `present` | `missing` / `present` | Campo ausente / presente. |

Um valor fora de um `enum` é recusado já no filtro, com a lista de valores permitidos.

## Saída compacta (recview)

```
Fact[2/37]{Id|Text|Tags}
f1|Uses Go 1.23\nin production|infra;data
f2|Value with \| a bar|
```

- Cabeçalho: `Tipo[mostrados/total]{campos}`, ou `Tipo[total]{...}` quando tudo foi mostrado.
- Uma linha por registro. `|` separa campos e `;` separa valores de uma lista; célula vazia
  significa campo ausente ou vazio.
- Escapes: `\\`, `\|`, `\;` e `\n`.

`--format rec` e `--format json` também estão disponíveis e diferenciam campo vazio de campo
ausente.

## CLI

```sh
agentrec describe memoria.rec
agentrec query memoria.rec -w 'Confidence = high' -w 'Tags has infra' -f Id,Text --sort -Created --limit 20
agentrec count memoria.rec -w 'Expires missing'
agentrec insert memoria.rec -t Fact -s Id=f51 -s 'Text=Usuário prefere pt-br' -s Tags=preferencia --actor agent:suporte
agentrec update memoria.rec -w 'Id = f51' --append Tags=idioma --actor agent:suporte
agentrec delete memoria.rec -w 'Id = f51'
agentrec validate memoria.rec
agentrec completion fish | source        # autocompletar (bash, zsh, fish, powershell)
```

As flags podem vir antes ou depois do arquivo. Cada comando tem `--help`.

- **Ator:** escritas exigem o ator, por `--actor` ou pela variável `AGENTREC_ACTOR`.
- **Valores:** `\n` dentro de um valor vira quebra de linha. Repita o campo (`-s Tags=a -s Tags=b`)
  para criar uma lista. `--json '{...}'` aceita o registro inteiro.
- **Trava:** escritas esperam até 5 s pela trava do arquivo; `AGENTREC_LOCK_TIMEOUT=30s` muda o
  limite. A trava usa o arquivo `ARQUIVO.lock`; ponha `*.lock` no `.gitignore` do seu projeto.

Códigos de saída: `0` sucesso; `1` erro de uso ou de validação; `2` conflito ou arquivo travado
(pode repetir); `3` erro interno.

## Servidor MCP

```sh
agentrec mcp memoria.rec tarefas.rec     # stdio; serve um ou mais arquivos
```

No Claude Code:

```sh
claude mcp add agentrec -- agentrec mcp /caminho/memoria.rec
```

Em clientes configurados por JSON:

```json
{ "mcpServers": { "agentrec": { "command": "agentrec", "args": ["mcp", "/caminho/memoria.rec"] } } }
```

- As ferramentas têm o mesmo nome das operações. Com um arquivo só, o parâmetro `file` nem
  aparece; com vários, aceita o caminho ou o nome do arquivo, desde que não seja ambíguo.
- Expirados e substituídos são incluídos com `include: ["expired", "superseded"]`.
- O ator padrão é `mcp:<nome do cliente>`. O parâmetro `actor` ou a variável `AGENTREC_ACTOR`
  têm precedência.
- O arquivo é relido a cada chamada, então edições feitas à mão aparecem na chamada seguinte.
- Erros voltam como resultado de ferramenta com `isError`, para o modelo poder se corrigir.

## Concorrência e segurança do arquivo

- Toda escrita trava `ARQUIVO.lock`, relê o arquivo, aplica a mudança e valida. Antes de gravar,
  confere se o arquivo mudou desde a leitura; se mudou, devolve código 2 ("file changed since
  it was read; retry").
- A gravação é atômica: arquivo temporário, `fsync` e `rename`, preservando as permissões. No
  Windows, se outro programa estiver com o arquivo aberto, o `rename` é tentado de novo por até
  2 s.
- **Limitação conhecida:** uma edição externa feita nos milissegundos entre a última conferência
  e o `rename` ainda pode ser sobrescrita.
