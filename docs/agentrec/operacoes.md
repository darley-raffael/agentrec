---
title: Operações
description: CLI, servidor MCP, filtros e a saída compacta recview.
---

# Operações

As nove operações de dados e as operações de [esquema](#esquema) existem na CLI e no servidor
MCP, com o mesmo comportamento: as duas interfaces chamam o mesmo código (`internal/ops`).

| Operação | O que faz |
|---|---|
| `describe` | Resume o esquema: campos, tipos, obrigatoriedade, valores permitidos e a documentação (`doc`). É curto de propósito (cerca de 170 tokens para 7 campos) para ir no início da sessão do agente. |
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

Sem `sort`, o `query` usa o `%sort` do arquivo e, sem ele, a ordem do arquivo; o `describe`
avisa quando há campo de data e não há `%sort`. Cada arquivo tem um tipo só, então as operações
não recebem tipo: a antiga flag `-t` dá erro explicando isso.

`upsert` exige `%key` e o valor da chave no registro; `auto` não gera a chave nele. A
chave é procurada também entre registros expirados e substituídos (criar outro com a mesma chave
violaria `%key`), e a resposta avisa quando o registro alterado estava oculto. Enviar só a chave
de um registro existente é recusado ("nothing to change").

## Condições

As condições combinam com E. Em listas, cada operador é aplicado a cada item, e a condição casa
se algum item casar (exceto `ne` e `nin`, que exigem que nenhum case).

| Operador (MCP) | CLI | Significado |
|---|---|---|
| `eq` / `ne` | `=` / `!=` | Igual / diferente, comparando pelo tipo declarado (número como número, data como data, `enum` em NFC). Em listas: contém / não contém o item. |
| `in` / `nin` | `in` / `nin` | Igual a algum / a nenhum dos valores, com a mesma comparação do `eq`. No MCP, o valor é um array; na CLI, valores separados por vírgula (`\,` para uma vírgula literal). Em listas: contém algum / nenhum dos itens. Registro sem o campo casa com `nin`. |
| `contains` | `~` ou `contains` | Trecho, sem diferenciar maiúsculas. Em listas: algum item contém o trecho (`Tags ~ fís` casa com `física`). |
| `has` | `has` | Valor inteiro, sem diferenciar maiúsculas. Em listas: algum item é igual ao valor (`Tags has física`). Em texto, compara o texto todo. |
| `word` | `word` | Palavra inteira (`CI` não casa com "exigência"). |
| `gt` / `lt` | `>` / `<` | Maior / menor, pelo tipo. |
| `gte` / `lte` | `>=` / `<=` | Maior ou igual / menor ou igual, pelo tipo. |
| `missing` / `present` | `missing` / `present` | Campo ausente / presente. |

Um valor fora de um `enum` é recusado já no filtro, com a lista de valores permitidos; em
`in`/`nin`, cada valor é conferido. Num campo `decimal`, os operadores de um valor só aceitam
vírgula decimal (`ficaram > 72,5`); em `in`/`nin` a vírgula separa valores, então use ponto. A
proveniência entra como `@created`, `@created_by`, `@updated` e `@updated_by`
(`-w '@created >= 2026-11-01'`).

## Mais próximo de um valor

```sh
agentrec query leituras.arec --nearest Idade=24 --per Video
```

Dos registros que satisfazem as condições, fica só o de `Idade` mais próxima de 24, um por
combinação de valores dos campos de `--per` (sem `--per`, um registro só). Funciona com campos
numéricos e de data. Registros sem o campo ficam de fora; no empate, fica o primeiro do arquivo.
Ordenação, `--fields`, `--limit` e `--expand` valem depois da escolha; sem `--sort`, o resultado
fica na ordem do arquivo. Registros sem o campo de `--per` formam o grupo de valor vazio (como no
`aggregate`). Declare o campo alvo com `%field`: num arquivo sem esquema, um único valor que não
é número faz o campo ser inferido como texto, e o `--nearest` é recusado. No MCP: `nearest` e
`per`.

## Agregações

```sh
agentrec aggregate leituras.arec --group-by Canal -m count -m avg:Ficaram --sort '-avg(Ficaram)'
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
- Escapes: `\\`, `\|` e `\n`; `\;` só em colunas de lista, onde o `;` separa itens.

Para pessoas, `--format table` (colunas alinhadas; células cortadas em `--width` caracteres,
padrão 40, mínimo 3, `0` desliga; caracteres largos como emoji podem desalinhar) e `--format md` (tabela Markdown, para colar em notas) valem no `query` e
no `aggregate`.

`--format rec` (os registros na forma do `.arec`) e `--format json` também estão disponíveis e
diferenciam campo vazio de campo ausente. Como nas outras saídas, a proveniência só aparece
quando projetada (`-f Id,@created`).

## CLI

```sh
agentrec describe memoria.arec
agentrec query memoria.arec -w 'Confidence = high' -w 'Tags has infra' -f Id,Text --sort -@created --limit 20
agentrec count memoria.arec -w 'Expires missing'
agentrec query memoria.arec -w 'Confidence in high,medium' -w '@created >= 2026-11-01' -w 'Tags nin rascunho'
agentrec query memoria.arec -w 'Id = f51' --expand Origem      # registros referenciados
agentrec aggregate memoria.arec --group-by Confidence -m count
agentrec insert memoria.arec -s Id=f51 -s 'Text=Usuário prefere pt-br' -s Tags=preferencia,idioma --actor agent:suporte
agentrec update memoria.arec -w 'Id = f51' --append Tags=rascunho --actor agent:suporte
agentrec upsert memoria.arec -s Id=f51 -s Confidence=high --unset Expires --actor agent:suporte
agentrec delete memoria.arec -w 'Id = f51'
agentrec validate memoria.arec --strict   # em pre-commit/CI: sai com 1 também se houver aviso
agentrec completion fish | source        # autocompletar (bash, zsh, fish, powershell)
```

As flags podem vir antes ou depois do arquivo. Cada comando tem `--help`.

- **Validação em pre-commit e CI:** o `validate` sai com 1 quando há erro; avisos (como
  referências `warn` quebradas) mantêm o código 0. `--strict` sai com 1 em qualquer aviso, e
  `--max-warnings N` só quando há mais de N, para aceitar os avisos antigos de um banco em adoção
  gradual e barrar os novos. O teto conta avisos, não quais são: corrigir um antigo abre espaço
  para um novo, então baixe o N à medida que corrigir.
- **Ator:** escritas exigem o ator, por `--actor` ou pela variável `AGENTREC_ACTOR`.
- **Valores:** `\n` dentro de um valor vira quebra de linha. Num campo de lista, `-s Tags=a,b` e
  `-s Tags=a -s Tags=b` dão dois itens; para um item com vírgula, use `--json '{...}'`, que
  aceita o registro inteiro. Num campo `decimal`, `-s Ficaram=72,6` grava `72.6`.
- **Trava:** escritas esperam até 5 s pela trava do arquivo; `AGENTREC_LOCK_TIMEOUT=30s` muda o
  limite. A trava usa um arquivo oculto ao lado do dado (`.memoria.arec.lock`; no Windows, com o
  atributo de oculto). Ele é vazio e fica depois da escrita de propósito: apagá-lo permitiria que
  dois processos tivessem a trava ao mesmo tempo. Ponha `*.lock` no `.gitignore` do seu projeto.

Códigos de saída: `0` sucesso; `1` erro de uso ou de validação; `2` conflito ou arquivo travado
(pode repetir); `3` erro interno.

## Esquema

`agentrec schema` cria um arquivo com o esquema e muda o esquema sem editar o cabeçalho à mão. No
MCP, é a ferramenta `schema`, com o parâmetro `op` e os mesmos dados.

```sh
agentrec schema init tarefas.arec --key id --field 'titulo line required' --field 'prazo date' --sort -prazo
agentrec schema add-field tarefas.arec status --type enum --values 'aberta:a fazer' --values feita --required --default aberta
agentrec schema set-doc tarefas.arec titulo='o que fazer' status.feita='concluída' '%type=tarefas do projeto'
agentrec schema rename-field tarefas.arec titulo nome
agentrec schema set-type tarefas.arec tags 'list line'
agentrec schema set-sort tarefas.arec -- -prazo id
agentrec schema derive leituras.arec video chave '^([^@]+)@'
agentrec schema drop-field tarefas.arec prazo --dry-run
```

| Operação | O que faz |
|---|---|
| `init FILE` | Cria o arquivo (que não pode existir) com `%agentrec`, `%type` (padrão: o nome do arquivo, convertido em nome válido: `minhas-tarefas` → `minhas_tarefas`), `%key`, `%sort` e os campos. `--field` recebe uma linha de `%field`; campos com propriedades vão em `--json` (abaixo). O campo da chave, se não estiver entre os campos, é declarado como `line`. Sem campos, o arquivo aceita qualquer campo. |
| `add-field FILE NOME` | Declara o campo depois do último `%field` (ou de `--after CAMPO`): `--type`, `--required`, `--unique`, `--doc`, `--values`, `--record`, `--file`, `--broken`, `--auto`, `--role`, ou o campo inteiro em `--json`. `--default` grava o valor nos registros que não têm o campo; sem ele, um campo `required` num arquivo com registros é recusado. Num arquivo sem `%field`, o primeiro `%field` fecha o esquema, então os outros campos dos registros são declarados junto, com o tipo deduzido dos valores (confira com `--dry-run`). `--values a,b,c` dá três valores; `--values 'a:documentação'` dá um valor documentado (a documentação pode ter vírgulas), um por flag. |
| `drop-field FILE NOME` | Remove a declaração, o campo de todos os registros e do `%sort` (que some se ficar vazio). Recusa a chave e a origem de um derivado. |
| `rename-field FILE DE PARA` | Renomeia na declaração, no `%key`, no `%sort`, na origem dos `derive:` e nos registros. Outros arquivos não mudam (um `ref` aponta para o valor da chave, não para o nome do campo), e comentários não são reescritos. |
| `set-type FILE NOME TIPO` | Troca o tipo, mantendo `required` e `unique`. Os valores não são convertidos: cada um precisa valer no tipo novo. As propriedades que não cabem no tipo novo saem (e a saída lista quais); as que ele exige vêm por `--values`, `--record`, `--file`. De valor para lista, cada valor vira lista de um item; de volta, um registro com mais de um item é recusado. |
| `set-doc FILE ALVO=TEXTO...` | Documenta campos (`campo`), valores de enum (`campo.valor`) e o tipo (`%type`, criado se faltar), vários numa operação. Texto vazio remove; `\n` quebra a linha. |
| `set-sort FILE [CAMPO\|-CAMPO]...` | Substitui o `%sort`; sem campos, remove. Campo desconhecido é recusado. Use `--` antes de um campo com `-`. |
| `derive FILE NOME ORIGEM REGEX` | Torna o campo calculado: grava `derive:`, tira o `required` e remove o campo dos registros. Cada valor gravado precisa ser igual ao calculado (comparado pelo tipo: `024` = `24` num `int`); senão, nada é gravado e a saída lista os registros divergentes. Um campo não declarado precisa de `--type`. |

- **Tudo ou nada:** se o resultado tiver qualquer erro de esquema ou de validação que o arquivo
  não tinha, nada é gravado e a mensagem lista os erros novos.
- **Só o que muda:** no cabeçalho, só as linhas das diretivas alteradas são reescritas;
  comentários, outras diretivas e a formatação feita à mão ficam idênticos. Registros alterados
  vão para a forma canônica, como em qualquer escrita.
- **Proveniência:** as operações de esquema não mudam `@created`/`@updated` e não pedem ator.
- **`--dry-run`** (MCP: `dry_run: true`) faz tudo, inclusive a validação, e mostra o resultado sem
  gravar; um erro na simulação é o mesmo da execução real.
- **Saída:** uma linha de resumo e as diretivas como ficaram (`- %sort status` para uma
  removida).

Um campo, no `--json` do `add-field`, nos `fields` do `init` e no MCP:

```json
{"name": "status", "type": "enum", "required": true, "doc": "situação",
 "values": ["aberta", {"value": "feita", "doc": "concluída"}]}
```

Os atributos são os da linha `%field` e das propriedades: `name`, `type` (`line`, `list ref`...),
`required`, `unique`, `doc`, `values`, `record` e `file` (texto ou array), `broken`, `derive`,
`role` e `auto`. O `--json` do `init` é o esquema inteiro: `{"type", "doc", "key", "sort",
"fields"}`.

## Importar

```sh
agentrec import memoria.rec -o memoria.arec            # recfile do agentrec 0.3 ou do GNU
agentrec import dados.rec --type Tarefa -o tarefas.arec # recfile com vários tipos: um por vez
agentrec import leituras.csv --key id -o leituras.arec
agentrec import dados.json -t Fato --schema-only        # só o esquema deduzido
```

**De um recfile (`.rec`):** é o caminho de migração dos arquivos do agentrec 0.3.

- O esquema é convertido: `%type`, `%mandatory`, `%singular`, `%key`, `%sort`, `%doc`, `%auto` e
  os descritores `%agentrec_*` viram `%field` com tipo e propriedades; campos repetidos viram
  `list`; `Created_by`/`Created_at` e `Updated_by`/`Updated_at` viram `@created` e `@updated`.
  Os campos ficam na ordem em que os descritores os citam (o `%allowed`, quando existe).
- O que não tem equivalente aparece como aviso na saída de erro, sem bloquear: `%constraint`,
  `%confidential`, `%size`, `%prohibit`, `%agentrec_nested`, tipos `range`, `size`, `field` e
  `regexp` (viram `line` ou `int`), datas fora de ISO e referências a outro tipo do mesmo
  recfile.
- Um `%agentrec_ref` para `x.rec` vira `record: x.arec`, com o aviso de que esse arquivo também
  precisa ser importado. Uma referência ao próprio tipo vira `record:` com o nome do `-o`.
- Um recfile com vários tipos exige `--type`; cada tipo vira um arquivo.
- A proveniência em formato antigo é convertida para RFC 3339 (sem fuso, assume UTC e avisa);
  atores com espaço ganham `_`. Comentários dentro de um registro vão para o início dele.
- Uma expiração só com data (`2026-12-31`), que já era inválida na 0.3, continua inválida: o
  import avisa e o `validate` aponta o registro.
- Para conferir a migração, compare a saída do `query --format json` antes e depois; o
  `validate` do arquivo novo também lista o que já estava inválido no antigo.

**De CSV, JSON ou JSONL:** lê CSV (com cabeçalho), JSON (array de objetos) ou JSONL (um objeto por
linha; `-` lê a entrada padrão com `--from`). Deduz `int`, `decimal`, `bool`, `date`, `datetime`
e `enum` (até 8 valores com alguma repetição), campos obrigatórios (presentes em todos os
registros), listas (arrays do JSON) e achata objetos (`Pai_filho`). Nomes de coluna viram nomes
válidos (`Título` → `Titulo`, `1ª visita` → `F_1_visita`). O nome do tipo vem de `--type` ou,
sem ele, do nome do `-o` (ou do arquivo de origem).

O resultado é conferido pelo `validate`; revise o esquema antes de usar. `-o` precisa terminar em
`.arec` e nunca sobrescreve um arquivo existente (no Windows, prefira `-o` a redirecionar com
`>`, que pode gravar em UTF-16).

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
agentrec mcp memoria.arec tarefas.arec   # stdio; serve um ou mais arquivos
```

No Claude Code:

```sh
claude mcp add agentrec -- agentrec mcp /caminho/memoria.arec
```

Em clientes configurados por JSON:

```json
{ "mcpServers": { "agentrec": { "command": "agentrec", "args": ["mcp", "/caminho/memoria.arec"] } } }
```

- O `describe` termina com a versão do servidor (`server: agentrec 0.4.0`). Se o executável no
  disco for trocado depois que o servidor subiu (por um `agentrec upgrade`), todas as respostas
  ganham um aviso no fim: `note: agentrec X is installed, but this MCP server is still Y; restart
  the MCP client to use the new version.`
- As ferramentas têm o mesmo nome das operações, mais `schema` (ver [Esquema](#esquema)): o
  servidor pode criar com `op: init` um arquivo que recebeu e que ainda não existe. Com um arquivo só, o parâmetro `file` nem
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
