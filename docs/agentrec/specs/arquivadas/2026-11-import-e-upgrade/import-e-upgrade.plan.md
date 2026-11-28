# Plano: importar CSV/JSON/JSONL e atualizar a própria ferramenta

> Status: **aprovado** em 2026-11-28 (por delegação). Spec: [import-e-upgrade.spec.md](import-e-upgrade.spec.md).

## Abordagem e decisões

- D-1: Pacote novo `internal/importer`: lê a origem em `[]map[string]any` (CSV vira strings),
  normaliza nomes, deduz o esquema e monta o texto do recfile com `rec.NewRecord(...).Canonical`.
  A saída é parseada e validada com `schema.Validate` antes de ser escrita.
- D-2: Enum só com valores `[A-Za-z0-9_-]+`, porque o GNU `recfix` recusa outros caracteres em
  `enum` (conferido: `.` e letras acentuadas são recusados).
- D-3: Datas: todos os valores aceitos por `schema.ParseDate`. Números: `schema.ParseInt` /
  `ParseReal` (sem `NaN`/infinito). Booleanos: só `true`/`false`, para não confundir `1`/`0` com
  números.
- D-4: Pacote novo `internal/upgrade`, com a URL da API, a URL de download, o executável e o
  cliente HTTP em variáveis do pacote, para os testes usarem um servidor local. Os nomes de
  arquivo seguem o `name_template` do goreleaser, como os scripts de instalação.
- D-5: Troca do executável: escrever `NOME.new` na mesma pasta, `chmod 0755` e `rename` por cima
  (no Windows, `rename` do atual para `.old` antes). Comparação de versões por SemVer numérica
  (`MAJOR.MINOR.PATCH`).
- D-6: O `upgrade` não fica disponível no MCP (o agente não deve trocar o binário do servidor).

- D-7: Correções da revisão (2026-11-28): tipos deduzidos só nas formas que o `recfix` aceita
  (o `validate` do agentrec é mais permissivo, e o resultado chegava a ser recusado pelo GNU);
  colisão de nomes comparando o caminho de origem (`a.b` contra `a_b`) e campo repetido no mesmo
  registro; cabeçalho repetido; chave numérica comparada pelo valor e conferida com
  `CheckValue`; fim do JSON exigido; linha nos erros de JSON; `;` como separador; valor só de
  espaços é vazio. No `upgrade`: `--check --version`; entradas de diretório ignoradas e binário
  vazio recusado; caminho do Windows numa variável para testes; `.new` apagado também quando a
  escrita falha; mensagens sugerem fechar clientes MCP.

## Ordem de construção

1. `importer` (CSV, JSON, JSONL, nomes, tipos, saída validada) e comando `import`.
2. `upgrade` com testes por servidor local, e comando `upgrade`.
3. Docs, changelog, revisão e arquivamento.
