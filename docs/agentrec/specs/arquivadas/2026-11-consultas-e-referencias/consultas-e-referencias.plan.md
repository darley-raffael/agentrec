# Plano: agregações, referências entre arquivos e expansão

> Status: **aprovado** em 2026-11-28 (decisões tomadas pelo agente por delegação do usuário;
> revisar as `D-n`). Spec: [consultas-e-referencias.spec.md](consultas-e-referencias.spec.md).

## Abordagem

Três etapas, cada uma com um commit, da menor para a maior:

1. **Chave pelo tipo:** normalização da chave no `schema`, usada pela validação e pelo `upsert`.
2. **`aggregate`:** operação nova em `ops` (arquivo próprio), com renderização própria; comando
   na CLI e ferramenta no MCP.
3. **Referências entre arquivos e `expand`:** `Env` ganha o diretório do arquivo e uma função de
   carga de outros arquivos; a validação recebe um resolvedor de chaves externas; `query` ganha
   `expand`.

## Arquivos/módulos afetados

| Arquivo | Mudança |
|---|---|
| `internal/schema/schema.go` | Descritor `%agentrec_ref`; `KeyNorm` |
| `internal/schema/validate.go` | Chave normalizada; `ValidateWith` com resolvedor de referências externas |
| `internal/ops/aggregate.go` (novo) | `Aggregate` |
| `internal/ops/expand.go` (novo) | Resolução das referências para `expand` |
| `internal/ops/ops.go`, `describe.go` | `Request.Expand/GroupBy/Metrics`, `Env.Dir/Load`, `Validate(d, env)`, upsert com chave normalizada; `describe` mostra a referência externa |
| `internal/render/render.go` | Tabela de agregação; registros expandidos |
| `internal/cli/cli.go`, `internal/mcp/server.go` | Comando e ferramenta `aggregate`; `--expand`/`expand`; `Env.Dir/Load` |
| `docs/agentrec/*.md`, `CHANGELOG.md` | Doc viva e changelog |

## Modelo de dados e contratos

```text
ops.Request += Expand []string, GroupBy []string, Metrics []string   // "count", "avg:Ficaram"
ops.Env     += Dir string, Load func(path string) (*rec.Document, error)
schema      += Refs map[field]ExtRef{File, Type}
```

**CLI:**

```sh
agentrec aggregate F [-t T] [-w ...] [--group-by A,B] [-m count -m avg:Ficaram] [--sort '-avg(Ficaram)'] [--limit N] [--format ...]
agentrec query F --expand Testes,Origem
```

**MCP:** a ferramenta `aggregate` recebe `{type, where, include, group_by[], metrics[], sort,
limit, format}`; `query` ganha `expand[]`.

**Saída do `aggregate` (recview):**

```text
Leitura[2]{Canal|count|avg(Ficaram)}
imensitude|9|76.41
zeca|14|61.2
```

## Decisões

- D-1: `aggregate` é uma operação nova, e não um modo do `count`.
  - Motivo: tem parâmetros próprios (`group_by`, `metrics`), e o nome diz ao modelo o que faz.
- D-2: As métricas são texto `função:campo` (`avg:Ficaram`), e `count` não tem campo.
  - Motivo: cabe num `-m` repetível na CLI e num array de strings no MCP, sem objeto aninhado.
- D-3: A saída do `aggregate` tem renderização própria: o `json` traz números como números; o
  `rec` usa os nomes de coluna como estão (é saída, não arquivo).
  - Alternativas descartadas: reaproveitar `render.Table` com registros sintéticos, o que
    exigiria nomes de campo válidos (`avg(X)` não é).
- D-4: `avg` é arredondado para 4 casas e impresso sem zeros à direita; `sum` de inteiros sai
  inteiro; `min` e `max` saem como o valor gravado.
- D-5: A referência entre arquivos é um descritor `%agentrec_ref`, e não uma extensão da sintaxe
  de `%type ... rec`.
  - Motivo: o GNU lê `%type` e poderia rejeitar um nome de tipo com caminho; descritores
    `%agentrec_*` ele aceita. O caminho é relativo ao diretório do arquivo, como um link
    Markdown.
- D-6: Outros arquivos são carregados por `Env.Load`; a validação recebe um resolvedor
  `func(file, typ) (keys, ok)` (`schema.ValidateWith`), e `ops.Validate` passa a receber `Env`.
  Sem `Load` (testes, chamadas sem contexto de arquivo), uma referência externa vira aviso
  "not checked".
- D-7: Na expansão em `json`, o valor vira o objeto do registro (campos do registro, listas como
  arrays). Em `recview`/`rec`, entram seções extras depois da principal, uma por tipo
  referenciado, na ordem da primeira citação.
- D-8: A chave normalizada vale para campo-chave com tipo `int`, `real` ou `range`; em outros
  tipos a comparação continua por texto. A forma gravada no arquivo não muda.

- D-9: Correções da revisão contra a spec (2026-11-28).
  - `Supersedes` passou a comparar pela chave normalizada (validação e ocultação); a chave
    normalizada tinha quebrado o `Supersedes` com chave numérica gravada fora da forma canônica.
  - Métricas: `NaN`/infinitos ilegíveis; `sum` de inteiros em `int64` exato (cai para ponto
    flutuante só se estourar); `sum` de reais arredondado a 10 casas; JSON emite o valor como
    número só quando ele já é um literal numérico válido (sem arredondar), e `null` em toda
    métrica vazia.
  - `group_by` agrupa campo numérico pela leitura numérica.
  - `expand`: arquivo externo ilegível não interrompe a consulta (valores ficam como texto,
    coerente com o aviso do `validate`); auto-referência por `%agentrec_ref` vira a mesma tabela
    de `%type rec`; objetos expandidos usam as listas do tipo referenciado; campo expandido
    precisa estar em `fields` quando há projeção; caminhos comparados depois de resolver links
    simbólicos.

## Riscos

- **Ferramentas MCP:** passam de 8 para 9; o esquema enviado no início da sessão cresce cerca de
  150 tokens.
- **Caminho relativo:** num servidor MCP com vários arquivos, cada arquivo resolve as referências
  pelo seu próprio diretório.
- **`ops.Validate` muda de assinatura:** CLI, MCP e testes precisam ser ajustados juntos.

## Ordem de construção

1. Chave normalizada pelo tipo.
2. `aggregate` em `ops` e na renderização; CLI; MCP.
3. `Env.Dir/Load` e `%agentrec_ref` na validação; `expand` em `ops` e na renderização; CLI e
   MCP.
4. Docs, changelog, `recfix` (CA-12), revisão e arquivamento.
