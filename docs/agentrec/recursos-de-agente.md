---
title: Recursos para agentes
description: Proveniência, expiração, substituição e referências entre arquivos.
---

# Recursos para agentes

## Proveniência

Cada registro guarda quem o criou e quem o alterou por último, em linhas reservadas no fim:

```
chave: capa-contradicao
status: hipotese
@created: 2026-11-25T09:12:00-03:00 agent:canal
@updated: 2026-11-28T18:13:00-03:00 agent:revisao
```

- O `insert` grava `@created`; toda escrita que altera o registro grava ou substitui o
  `@updated`. A data vem primeiro, em RFC 3339 com fuso.
- O ator vem de `--actor`, da variável `AGENTREC_ACTOR` ou, no MCP, do nome do cliente
  (`mcp:<nome>`). Sem ator, a escrita é recusada. O ator não pode ter espaços (`agent:canal`).
- As linhas `@` não são declaradas no esquema e não podem ser escritas pelo agente. Registros
  sem elas, criados à mão, são válidos. Uma data inválida numa linha `@` é erro no `validate`.
- Nas consultas, a proveniência aparece como campos virtuais: `@created` e `@updated` (data e
  hora), `@created_by` e `@updated_by` (o ator). Valem em `-w`, `-f`, `--sort`, `--group-by` e
  `--nearest`, e só saem no resultado quando projetados:

```sh
agentrec query memoria.arec -w '@created >= 2026-11-01' --sort -@updated -f Id,@updated_by
```

## Expiração

Um campo `datetime` com `role: expires` marca a validade do registro:

```
%field validade datetime
  role: expires
```

- Registros expirados não aparecem em `query`, `count`, `update` nem `delete`, a menos que sejam
  incluídos explicitamente (`--include-expired`, ou `include: ["expired"]` no MCP). Quando há
  registros ocultos que satisfariam o filtro, `update` e `delete` avisam quantos são.
- O valor precisa de data, hora e fuso; sem fuso, é erro de tipo.

## Substituição

Um campo `ref` (ou `list ref`) com `role: supersedes`, apontando para o próprio arquivo, declara
os registros que um registro substitui:

```
%field substitui list ref
  record: memoria.arec
  role: supersedes
```

- O substituído fica oculto, da mesma forma que os expirados (`--include-superseded`).
- Se o substituto expirar, o registro antigo volta a aparecer.
- Uma chave inexistente, um ciclo (A substitui B, B substitui A) ou um registro que substitui a
  si mesmo são erros de validação, e a escrita que os criaria é recusada.
- Exige `%key`; sem chave, a substituição gera só um aviso.
- Cada papel (`expires`, `supersedes`) aparece no máximo uma vez por arquivo.

## Referências entre arquivos

Como cada arquivo tem um tipo, as referências apontam para arquivos:

```
%field origem ref
  record: canais.arec
  file: ../estudos/{}.md
  broken: warn
%field testes list ref
  record: leituras.arec
```

- `record:` aponta para a chave de outro `.arec` (ou do próprio arquivo); `file:` aponta para um
  arquivo no disco, com `{}` no lugar do valor e `*` para partes do nome que o valor não tem
  (`file: ../estudos/*-{}.md` acha `2026-11-26-primeiros-3s.md`). Com vários destinos, vale o
  primeiro que casar.
- Com `broken: warn`, referências quebradas desse campo são avisos: o `validate` lista e as
  escritas passam. Serve para adotar referências aos poucos num banco que já tem referências
  antigas quebradas. Para barrar referências quebradas novas num pre-commit ou CI, use
  `validate --max-warnings N` (ou `--strict`).
- Os caminhos são relativos ao diretório do arquivo que declara (como um link Markdown);
  caminho absoluto também vale.
- `validate` e toda escrita conferem que cada valor existe. Se o arquivo de um `record:` não
  existe, ou não tem `%key`, o resultado é um aviso ("not checked"), não erro.
- `query --expand origem,testes` (MCP: `expand`) traz os registros referenciados: no `json`,
  como objetos no lugar do valor; no `recview` e no `rec`, em tabelas depois da principal
  (`Canal@canais.arec[1]{...}`), sem repetição. Valores que apontam para arquivos (`file:`)
  ficam como estão.
- Se o outro arquivo não pode ser lido, o `expand` mantém os valores como texto (o `validate`
  avisa). Com projeção (`--fields`), o campo expandido precisa estar nela.
- O caminho de `record:` pode apontar para qualquer arquivo legível, inclusive fora dos arquivos
  servidos pelo MCP.
- A referência reversa ("quem cita esta leitura?") é uma consulta comum no arquivo que
  referencia: `agentrec query aprendizados.arec -w 'testes has C007@48h'`.
