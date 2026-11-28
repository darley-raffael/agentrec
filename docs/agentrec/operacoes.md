---
title: Operações
description: CLI, servidor MCP, filtros e a saída compacta recview.
---

# Operações

As nove operações existem na CLI e no servidor MCP, com o mesmo comportamento: as duas
interfaces chamam o mesmo código (`internal/ops`).

| Operação | O que faz |
|---|---|
| `describe` | Resume os tipos: campos, tipos, obrigatoriedade, valores permitidos e `%doc`. É curto de propósito (cerca de 170 tokens para 7 campos) para ir no início da sessão do agente. |
| `query` | Lista registros que satisfazem as condições, com projeção de campos, ordenação e limite (padrão: 100). |
| `count` | Só a quantidade de registros. Use em toda pergunta do tipo "quantos". |
| `aggregate` | `count`, `sum`, `avg`, `min` e `max` sobre os registros filtrados, opcionalmente por grupo (`group_by`). Use para totais, médias e comparações entre grupos. |
| `insert` | Cria um registro, convertendo os valores para os tipos declarados. |
| `update` | `set` substitui valores (`null`/`--unset` remove o campo); `append` acrescenta a uma lista e a cria se não existir. Usar os dois no mesmo campo é recusado. |
| `upsert` | Grava um registro pela chave: cria se a chave não existe; se existe, altera só os campos enviados (`null`/`--unset` remove) e mantém os outros. Responde `inserted <chave>` ou `updated <chave>`. |
| `delete` | Remove registros. |
| `validate` | Confere o arquivo inteiro, inclusive o que foi editado à mão, e lista os problemas com a linha. |

`update` e `delete` exigem ao menos uma condição e aceitam `--expect N` (MCP: `expect`): se a
quantidade de registros afetados for outra, nada é gravado e a saída é 2 (conflito). Serve como
trava otimista: `update -w 'Id = x' -w 'Status = hipotese' --set Status=ok --expect 1` falha se o
registro já não estiver em `hipotese`.

Sem `sort`, o `query` usa o `%sort` do tipo e, sem ele, a ordem do arquivo; o `describe` avisa
quando o tipo tem campo de data e não tem `%sort`. Quando o arquivo tem mais de um tipo, as
operações exigem o tipo.

`upsert` exige `%key` no tipo e o valor da chave no registro; `%auto` não gera a chave nele. A
chave é procurada também entre registros expirados e substituídos (criar outro com a mesma chave
violaria `%key`), e a resposta avisa quando o registro alterado estava oculto. Enviar só a chave
de um registro existente é recusado ("nothing to change").

## Condições

As condições combinam com E.

| Operador (MCP) | CLI | Significado |
|---|---|---|
| `eq` / `ne` | `=` / `!=` | Igual / diferente, comparando pelo tipo declarado (número como número, data como data). Em listas: contém / não contém o item. |
| `in` / `nin` | `in` / `nin` | Igual a algum / a nenhum dos valores, com a mesma comparação do `eq`. No MCP, o valor é um array; na CLI, valores separados por vírgula (`\,` para uma vírgula literal). Em listas: contém algum / nenhum dos itens. Registro sem o campo casa com `nin`. |
| `contains` | `~` ou `has` | Em texto: substring, sem diferenciar maiúsculas. Em listas: o item inteiro. |
| `word` | `word` | Palavra inteira (`CI` não casa com "exigência"). |
| `gt` / `lt` | `>` / `<` | Maior / menor, pelo tipo. |
| `gte` / `lte` | `>=` / `<=` | Maior ou igual / menor ou igual, pelo tipo. |
| `missing` / `present` | `missing` / `present` | Campo ausente / presente. |

Um valor fora de um `enum` é recusado já no filtro, com a lista de valores permitidos; em
`in`/`nin`, cada valor é conferido.

## Mais próximo de um valor

```sh
agentrec query leituras.rec --nearest Idade=24 --per Video
```

Dos registros que satisfazem as condições, fica só o de `Idade` mais próxima de 24, um por
combinação de valores dos campos de `--per` (sem `--per`, um registro só). Funciona com campos
numéricos e de data. Registros sem o campo ficam de fora; no empate, fica o primeiro do arquivo.
Ordenação, `--fields`, `--limit` e `--expand` valem depois da escolha; sem `--sort`, o resultado
fica na ordem do arquivo. Registros sem o campo de `--per` formam o grupo de valor vazio (como no
`aggregate`). Declare `%type` no campo alvo: sem ele, um único valor que não é número faz o campo
ser inferido como texto, e o `--nearest` é recusado. No MCP: `nearest` e `per`.

## Agregações

```sh
agentrec aggregate leituras.rec --group-by Canal -m count -m avg:Ficaram --sort '-avg(Ficaram)'
```

```
Leitura[2]{Canal|count|avg(Ficaram)}
imensitude|9|76.41
zeca|14|61.2
```

- Métricas (`-m`, repetível; no MCP, `metrics`): `count`, `sum:CAMPO`, `avg:CAMPO`,
  `min:CAMPO`, `max:CAMPO`. Sem métrica, vale `count`.
- `sum` e `avg` exigem campo numérico. `min` e `max` comparam pelo tipo (número, data ou texto).
  Registros sem o campo, ou com valor ilegível no tipo, ficam fora da métrica (mas contam no
  `count`). `avg` sai com até 4 casas.
- `--group-by A,B` calcula por combinação de valores. Registro sem o campo vai para o grupo vazio;
  campo de lista põe o registro num grupo por item.
- `--sort` aceita uma coluna do resultado (`-coluna` para decrescente); o padrão é a ordem dos
  valores de grupo. `--limit` limita os grupos. No `json`, as métricas são números.

## Saída compacta (recview)

```
Fact[2/37]{Id|Text|Tags}
f1|Uses Go 1.23\nin production|infra;data
f2|Value with \| a bar|
```

- Cabeçalho: `Tipo[mostrados/total]{campos}`, ou `Tipo[total]{...}` quando tudo foi mostrado.
- Uma linha por registro. `|` separa campos e `;` separa valores de uma lista; célula vazia
  significa campo ausente ou vazio.
- Escapes: `\\`, `\|` e `\n`; `\;` só em colunas de lista, onde o `;` separa itens. O `;` separa
  itens de qualquer lista, mesmo de uma lista gravada numa linha com outro separador.

Para pessoas, `--format table` (colunas alinhadas; células cortadas em `--width` caracteres,
padrão 40, mínimo 3, `0` desliga; caracteres largos como emoji podem desalinhar) e `--format md` (tabela Markdown, para colar em notas) valem no `query` e
no `aggregate`.

`--format rec` e `--format json` também estão disponíveis e diferenciam campo vazio de campo
ausente.

## CLI

```sh
agentrec describe memoria.rec
agentrec query memoria.rec -w 'Confidence = high' -w 'Tags has infra' -f Id,Text --sort -Created --limit 20
agentrec count memoria.rec -w 'Expires missing'
agentrec query memoria.rec -w 'Confidence in high,medium' -w 'Created >= 2026-11-01' -w 'Tags nin rascunho'
agentrec query memoria.rec -w 'Id = f51' --expand Origem      # registros referenciados
agentrec aggregate memoria.rec --group-by Confidence -m count
agentrec insert memoria.rec -t Fact -s Id=f51 -s 'Text=Usuário prefere pt-br' -s Tags=preferencia --actor agent:suporte
agentrec update memoria.rec -w 'Id = f51' --append Tags=idioma --actor agent:suporte
agentrec upsert memoria.rec -s Id=f51 -s Confidence=high --unset Expires --actor agent:suporte
agentrec delete memoria.rec -w 'Id = f51'
agentrec validate memoria.rec --strict   # em pre-commit/CI: sai com 1 também se houver aviso
agentrec completion fish | source        # autocompletar (bash, zsh, fish, powershell)
```

As flags podem vir antes ou depois do arquivo. Cada comando tem `--help`.

- **Validação em pre-commit e CI:** o `validate` sai com 1 quando há erro; avisos (como
  referências `warn` quebradas) mantêm o código 0. `--strict` sai com 1 em qualquer aviso, e
  `--max-warnings N` só quando há mais de N, para aceitar os avisos antigos de um banco em adoção
  gradual e barrar os novos. O teto conta avisos, não quais são: corrigir um antigo abre espaço
  para um novo, então baixe o N à medida que corrigir.
- **Ator:** escritas exigem o ator, por `--actor` ou pela variável `AGENTREC_ACTOR`.
- **Valores:** `\n` dentro de um valor vira quebra de linha. Repita o campo (`-s Tags=a -s Tags=b`)
  para criar uma lista. `--json '{...}'` aceita o registro inteiro.
- **Trava:** escritas esperam até 5 s pela trava do arquivo; `AGENTREC_LOCK_TIMEOUT=30s` muda o
  limite. A trava usa um arquivo oculto ao lado do dado (`.memoria.rec.lock`; no Windows, com o
  atributo de oculto). Ele é vazio e fica depois da escrita de propósito: apagá-lo permitiria que
  dois processos tivessem a trava ao mesmo tempo. Ponha `*.lock` no `.gitignore` do seu projeto.

Códigos de saída: `0` sucesso; `1` erro de uso ou de validação; `2` conflito ou arquivo travado
(pode repetir); `3` erro interno.

## Importar dados

```sh
agentrec import leituras.csv -t Leitura --key id -o leituras.rec
agentrec import dados.json -t Fato --schema-only        # só o esquema deduzido
```

Lê CSV (com cabeçalho), JSON (array de objetos) ou JSONL (um objeto por linha; `-` lê a entrada
padrão com `--from`). Deduz `int`, `real`, `bool`, `date` e `enum` (até 8 valores com alguma repetição, só com letras
sem acento, números, `_` e `-`), sempre nas formas que o GNU recutils aceita, `%mandatory` (campos presentes em todos os
registros), listas (arrays do JSON, com `%agentrec_list`) e objetos (`Pai_filho`, com
`%agentrec_nested`). Nomes de coluna viram nomes válidos (`Título` → `Titulo`, `1ª visita` →
`F_1_visita`). O resultado é conferido pelo `validate`; revise o esquema antes de usar. `-o` nunca
sobrescreve um arquivo existente (no Windows, prefira `-o` a redirecionar com `>`, que pode gravar
em UTF-16).

## Atualizar o agentrec

```sh
agentrec upgrade            # instala a última release, se for mais nova
agentrec upgrade --check    # só informa
agentrec upgrade --version 0.2.0
```

Baixa o arquivo do sistema na release do GitHub, confere o SHA-256 com o `checksums.txt` e troca
o executável em uso. Um build de desenvolvimento só é trocado com `--force`. A troca funciona com
clientes MCP abertos, inclusive no Windows (onde o executável em uso é movido para
`agentrec.exe.old` e removido no próximo upgrade), mas um `agentrec mcp` que já estava rodando
continua na versão antiga até o cliente ser reiniciado (as respostas dele avisam isso). O
script de instalação, no Windows, ainda exige fechar os clientes. O comando não existe no MCP.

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

- O `describe` termina com a versão do servidor (`server: agentrec 0.3.2`). Se o executável no
  disco for trocado depois que o servidor subiu (por um `agentrec upgrade`), todas as respostas
  ganham um aviso no fim: `note: agentrec X is installed, but this MCP server is still Y; restart
  the MCP client to use the new version.`
- As ferramentas têm o mesmo nome das operações. Com um arquivo só, o parâmetro `file` nem
  aparece; com vários, aceita o caminho ou o nome do arquivo, desde que não seja ambíguo.
- Expirados e substituídos são incluídos com `include: ["expired", "superseded"]`.
- O ator padrão é `mcp:<nome do cliente>`. O parâmetro `actor` ou a variável `AGENTREC_ACTOR`
  têm precedência.
- O arquivo é relido a cada chamada, então edições feitas à mão aparecem na chamada seguinte.
- Erros voltam como resultado de ferramenta com `isError`, para o modelo poder se corrigir.

## Concorrência e segurança do arquivo

- Toda escrita trava `.ARQUIVO.lock`, relê o arquivo, aplica a mudança e valida. Antes de gravar,
  confere se o arquivo mudou desde a leitura; se mudou, devolve código 2 ("file changed since
  it was read; retry").
- A gravação é atômica: arquivo temporário, `fsync` e `rename`, preservando as permissões. No
  Windows, se outro programa estiver com o arquivo aberto, o `rename` é tentado de novo por até
  2 s.
- **Limitação conhecida:** uma edição externa feita nos milissegundos entre a última conferência
  e o `rename` ainda pode ser sobrescrita.
