# agentrec — MVP

> Status: **aprovada** em 2026-11-27.

## Contexto e objetivo

Agentes de IA precisam guardar e consultar informação estruturada: memória (fatos, decisões,
preferências), tarefas e specs, bases de conhecimento pequenas, saídas estruturadas e
configuração. Hoje isso fica em Markdown, JSON, YAML, CSV ou TOON, e o agente lê e edita o
arquivo inteiro no contexto. O benchmark ([anexos/validacao-benchmark.md](anexos/validacao-benchmark.md))
mostrou que esse caminho é caro e erra: contagens e filtros acertam 7–21%, edições em massa
acertam 25–50% e o JSON chega a ser corrompido.

O **agentrec** guarda os dados num arquivo de texto compatível com GNU recfile, legível e
versionável no git, e dá ao agente **operações** para descrever, consultar, contar e alterar os
registros, por linha de comando e por servidor MCP. O agente nunca edita o arquivo diretamente;
humanos podem editar à mão. Toda escrita é validada contra o esquema do arquivo.

Objetivo do MVP: substituir o protótipo do benchmark por uma ferramenta real, multiplataforma,
mantendo (ou superando) os resultados da Fase 2.

## Regras de negócio

### Formato e compatibilidade

- RN-1: O agentrec lê qualquer arquivo recfile válido segundo o GNU recutils, inclusive com
  vários tipos de registro, comentários (`#`), continuação de linha (`+ ` e `\` no fim da linha)
  e descritores (`%rec`, `%key`, `%type`, `%mandatory`, `%unique`, `%allowed`, `%doc` e demais).
- RN-2: Todo arquivo escrito pelo agentrec continua sendo um recfile válido para o GNU recutils.
  Os recursos próprios do agentrec (proveniência, validade, substituição) são representados com
  construções que o GNU recutils aceita.
- RN-3: Uma escrita altera no arquivo apenas os registros afetados. Registros não tocados,
  comentários, ordem dos registros e formatação feita por humanos são preservados byte a byte.
- RN-4: Registros novos ou alterados são escritos num formato canônico: um campo por linha,
  ordem de campos estável e texto multilinha com continuação `+ `.
- RN-5: O agentrec aceita arquivos com finais de linha LF ou CRLF e mantém o estilo que o arquivo
  já usa. Arquivos novos usam LF. O conteúdo é UTF-8.

### Esquema e validação

- RN-6: O esquema de cada tipo de registro vem dos descritores do próprio arquivo. No MVP são
  aplicados:
  - `%key`, `%mandatory`, `%unique`, `%allowed`, `%prohibit`, `%singular` e `%size`
    (quantidade de registros);
  - `%type` e `%typedef`, com os tipos inteiro, decimal, intervalo, booleano, data, enumeração,
    linha, tamanho, expressão regular, e-mail, UUID, nome de campo e referência a outro tipo de
    registro (a chave referenciada precisa existir);
  - `%auto`: `insert` gera o valor do campo (sequência inteira, UUID ou data, conforme o tipo)
    quando ele não é informado, para que o agente não precise inventar chaves;
  - `%sort`: define a ordem padrão dos resultados de `query`. O arquivo **não** é reordenado
    (RN-3).

  Os demais descritores (`%constraint`, `%confidential`) são preservados e aparecem como "não
  aplicados" na descrição do esquema.
- RN-7: Toda operação de escrita é validada antes de ser aplicada. Se qualquer registro
  resultante violar o esquema, nada é gravado (tudo ou nada) e a resposta diz qual registro,
  qual campo e qual regra falhou, além de como corrigir (por exemplo, listando os valores
  permitidos).
- RN-8: Uma operação de validação verifica o arquivo inteiro, inclusive o que foi editado à mão,
  e informa cada problema com a linha do arquivo, o registro e a regra violada.
- RN-9: Um tipo de registro sem descritores é aceito; nesse caso o esquema é inferido dos dados
  (campos existentes e em quantos registros aparecem) apenas para descrição, sem bloquear
  escritas.

### Operações

- RN-10: As operações do MVP são: `describe`, `query`, `count`, `insert`, `update`, `delete` e
  `validate`. Elas têm o mesmo comportamento na linha de comando e no servidor MCP.
- RN-11: `describe` retorna, para cada tipo de registro: nome, quantidade de registros, chave, e
  para cada campo o tipo, se é obrigatório ou em quantos registros aparece, valores permitidos
  (quando definidos ou quando há poucos valores distintos) e a documentação (`%doc`). A resposta
  é curta o bastante para entrar no início da sessão de um agente.
- RN-12: Condições de filtro combinam com E e suportam: igual, diferente, contém (substring em
  texto; item em campo repetido, isto é, campo que aparece mais de uma vez em algum registro),
  palavra inteira, ausente, presente, maior que e menor que.
  Comparações usam o tipo declarado do campo (número compara como número, data como data).
- RN-13: `query` retorna os registros que satisfazem as condições, com projeção opcional de
  campos, ordenação opcional por um campo e limite de quantidade. A resposta informa o total
  encontrado e quantos foram mostrados.
- RN-14: A saída padrão de `query` é a visão compacta (`recview`): uma linha de cabeçalho com o
  tipo, a quantidade e os campos; uma linha por registro; `|` como separador; campo vazio quando
  ausente; campos repetidos unidos por `;`; quebras de linha, `|`, `;` e `\` escapados. Também
  é possível pedir a saída em recfile ou em JSON.
- RN-15: `count` retorna apenas o número de registros que satisfazem as condições.
- RN-16: `insert` cria um registro. O valor de cada campo é convertido para o tipo declarado; se
  a conversão falhar, a operação é recusada (RN-7).
- RN-17: `update` altera os registros que satisfazem as condições, com duas ações: substituir o
  valor de um campo ou acrescentar itens a um campo repetido (criando-o se não existir). Usar as
  duas ações no mesmo campo, na mesma chamada, é recusado com uma explicação.
- RN-18: `update` e `delete` exigem ao menos uma condição; não existe alteração ou remoção de
  todos os registros sem filtro explícito.
- RN-19: Escritas retornam um resumo curto do efeito (por exemplo, "3 registros alterados:
  t4, t9, t12").
- RN-20: Quando o arquivo tem mais de um tipo de registro, as operações exigem o tipo; quando
  tem só um, ele é implícito.
- RN-21: Mensagens de erro são curtas, dizem o que estava errado e como corrigir, e nunca
  exigem que o agente leia o arquivo para entender o problema.

### Recursos para agentes

- RN-22 (proveniência): `insert` e `update` registram automaticamente quem fez a alteração
  e quando (data e hora com fuso). O ator é informado por parâmetro em cada chamada; sem
  parâmetro, vale o valor de uma variável de ambiente; no servidor MCP, o padrão é a
  identificação do cliente MCP. Sem nenhum desses, a escrita é recusada. A criação e a última alteração ficam registradas separadamente.
- RN-23: Registros sem proveniência (por exemplo, criados à mão) são válidos.
- RN-24 (validade): um registro pode ter data e hora de expiração, sempre com fuso (por exemplo,
  `2026-12-31T23:59:00-03:00`). Registros expirados não aparecem em
  `query` nem em `count`, a menos que a consulta peça explicitamente para incluí-los.
- RN-25 (substituição): um registro pode declarar que substitui outro registro do mesmo tipo,
  pela chave. Registros substituídos não aparecem em `query` nem em `count`, a menos que a
  consulta peça para incluí-los. A referência a uma chave inexistente é um erro de validação.
- RN-32: Os recursos de agente são declarados por descritores com prefixo `%agentrec_` (nome só
  com letras, dígitos e `_`), que indicam quais campos guardam proveniência, expiração e
  substituição. Os valores ficam em campos comuns, visíveis e consultáveis também pelo GNU
  recutils. Sem esses descritores, valem nomes de campo padrão definidos no plano.
- RN-26: Uma substituição não pode formar ciclo (A substitui B, B substitui A); isso é um erro
  de validação.

### Concorrência e plataforma

- RN-27: Cada operação lê o estado atual do arquivo; o servidor MCP não guarda cópia do arquivo
  entre chamadas, de modo que edições feitas à mão aparecem na operação seguinte.
- RN-28: Uma escrita nunca deixa o arquivo parcialmente gravado, mesmo se o processo for
  interrompido.
- RN-29: Duas escritas simultâneas no mesmo arquivo (de agentes ou da linha de comando) não
  perdem dados: uma espera a outra ou falha com uma mensagem clara.
- RN-30: Se o arquivo mudou entre a leitura e a gravação de uma operação, a escrita é recusada
  com uma mensagem pedindo para repetir a operação.
- RN-31: O agentrec roda em Linux, Windows e macOS (x86-64 e ARM64) como um único executável,
  sem exigir a instalação de outra linguagem ou runtime.

## Casos de borda e erros

- Arquivo inexistente: operações de leitura falham com mensagem clara; `insert` cria o arquivo
  somente se o tipo for informado (sem esquema, RN-9).
- Arquivo com erro de sintaxe recfile: operações de escrita são recusadas; `validate` aponta a
  linha.
- Arquivo editado à mão com registro que viola o esquema: leituras funcionam; escritas que não
  tocam esse registro funcionam; `validate` o aponta.
- Chave duplicada já existente no arquivo: tratada como erro de validação; `insert` com chave
  existente é recusado.
- Campo desconhecido em filtro ou escrita: recusado, listando os campos existentes do tipo.
- Valor com `|`, `;`, `\` ou quebra de linha: a visão compacta escapa e o valor é preservado
  intacto no arquivo.
- Campo repetido (lista) com um único valor: tratado como lista de um item.
- Filtro que não encontra registros: `query` retorna total 0 e `update`/`delete` informam
  "0 registros", sem erro.
- Data de expiração inválida ou sem fuso: erro de validação, com um exemplo do formato aceito.
- Ator não informado numa escrita: recusada, explicando as três formas de informá-lo.
- Arquivo grande demais para a meta de desempenho: as operações funcionam, apenas mais devagar.

## Critérios de aceite

- CA-1 (RN-1, RN-2): Dado um conjunto de recfiles de referência do GNU recutils, quando o
  agentrec lê e regrava cada um sem alterações, então o resultado é idêntico ao original e é
  aceito pelo `recfix` do GNU recutils.
- CA-2 (RN-2): Dado um arquivo após operações com proveniência, validade e substituição,
  quando passado ao `recfix`, então não há erros.
- CA-3 (RN-3, RN-4): Dado um arquivo com comentários e formatação manual, quando um registro é
  alterado via `update`, então o diff do git mostra mudanças apenas nas linhas desse registro.
- CA-4 (RN-5): Dado um arquivo com CRLF, quando um registro é inserido, então o arquivo continua
  inteiro em CRLF.
- CA-5 (RN-6, RN-7): Dado um tipo com `%type: Status enum pendente concluida`, quando um
  `update` tenta gravar `Status: feito`, então nada é gravado e o erro lista os valores
  permitidos. *(Revisado em 2026-11-27: no GNU recutils, `%allowed` lista os **campos**
  permitidos, não valores; valores permitidos são declarados com `%type ... enum`.)*
- CA-6 (RN-7): Dado um `update` que afeta 10 registros e viola o esquema em 1, quando executado,
  então nenhum dos 10 é alterado.
- CA-7 (RN-8): Dado um arquivo editado à mão com um campo obrigatório faltando, quando
  `validate` é executado, então o problema é reportado com a linha e o registro.
- CA-8 (RN-11): Dado o dataset `memoria` de 50 registros do benchmark, quando `describe` é
  executado, então a resposta lista todos os campos com tipo, obrigatoriedade e valores
  permitidos e tem menos de 400 tokens (o200k_base).
- CA-9 (RN-12, RN-15): Dado um campo inteiro `Porta`, quando `count` filtra `Porta maior que 1000`,
  então a comparação é numérica (`9000` > `1000`, e não comparação de texto).
- CA-10 (RN-13, RN-14): Dado um registro cujo texto contém `|` e uma quebra de linha, quando
  retornado por `query` em `recview`, então o valor aparece escapado e, ao ser lido de volta,
  é idêntico ao original.
- CA-11 (RN-17): Dado um registro sem o campo `Tags`, quando um `update` acrescenta `infra` a
  `Tags`, então o registro passa a ter `Tags: infra`; quando a mesma chamada também substitui
  `Tags`, então a operação é recusada com explicação.
- CA-12 (RN-18): Quando `update` ou `delete` são chamados sem condição, então são recusados.
- CA-13 (RN-20): Dado um arquivo com tipos `Fato` e `Tarefa`, quando `query` é chamado sem tipo,
  então é recusado informando os tipos disponíveis.
- CA-14 (RN-22, RN-23): Dado um `insert` feito pelo ator `agente:suporte`, quando o registro é
  lido, então ele contém o ator e a data/hora de criação com fuso; um registro criado à mão sem
  esses campos passa em `validate`; um `insert` sem ator por parâmetro, variável de ambiente
  nem cliente MCP é recusado.
- CA-15 (RN-24): Dado um registro com expiração ontem, quando `count` é executado sem pedir
  expirados, então ele não é contado; pedindo expirados, é contado.
- CA-16 (RN-25, RN-26): Dado `f2` que substitui `f1`, quando `query` é executado, então `f1` não
  aparece; quando `f1` passa a substituir `f2`, então `validate` aponta o ciclo.
- CA-17 (RN-27, RN-30): Dado o servidor MCP em execução, quando um humano edita o arquivo e o
  agente faz uma `query` em seguida, então o resultado reflete a edição.
- CA-18 (RN-28, RN-29): Dados 20 `insert` simultâneos de processos diferentes no mesmo arquivo,
  quando todos terminam, então há 20 registros novos (ou falhas explícitas para os que não
  gravaram) e o arquivo é válido.
- CA-19 (RN-31): O mesmo conjunto de testes passa em Linux, Windows e macOS.
- CA-20 (RN-10, benchmark): Dado o benchmark da Fase 2 executado contra o servidor MCP do
  agentrec em vez do protótipo, então leitura e edição alcançam pelo menos o resultado do
  protótipo (100% com gpt-4.1 e gpt-4.1-mini nos datasets de 50 registros), com consumo de
  tokens **até 25% acima** do protótipo. *(Revisado em 2026-11-28, P-6: o critério original era
  "igual ou menor"; o excedente vem de recursos que o protótipo não tinha. Medido: +12% na
  leitura e +21% a +24% na edição.)*
- CA-21 (desempenho): Dado um arquivo de 10.000 registros, quando `query` ou `update` são
  executados, então respondem em menos de 500 ms numa máquina comum.
- CA-22 (RN-6): Dado um tipo com `%auto: Id` e `%type: Id int`, quando um `insert` não informa
  `Id`, então o registro recebe o maior `Id` existente + 1.
- CA-23 (RN-6): Dado `%type: Autor rec Pessoa`, quando um `insert` informa um `Autor`
  inexistente em `Pessoa`, então a operação é recusada.
- CA-24 (RN-6, RN-3): Dado `%sort: Criado`, quando `query` é executado, então os resultados vêm
  ordenados por `Criado` e o arquivo não muda.

## Fora do escopo

- Orçamento de tokens nas consultas (priorizar o que cabe num limite): próxima versão.
- Objetos aninhados: o formato continua plano; dados aninhados são achatados em nomes de campo
  (`Opcoes_timeout_ms`).
- Junções entre tipos de registro em consultas (as referências são só validadas).
- Descritores do GNU recutils de criptografia (`%confidential`) e restrições arbitrárias
  (`%constraint`): preservados, mas não aplicados.
- Índices, bancos auxiliares ou arquivos acima de cerca de 100 mil registros.
- Servidor de rede multiusuário, interface gráfica e sincronização entre máquinas.
- Histórico de versões dentro do arquivo (o histórico fica no git).

## Perguntas em aberto

Nenhuma.

### Respondidas (2026-11-27)

- P-1: Entram no MVP os descritores necessários para agentes e para ler esquemas reais:
  `%prohibit`, `%singular`, `%size`, `%typedef`, `%auto`, `%sort` e todos os tipos de `%type`.
  Ficam de fora `%constraint` e `%confidential` (RN-6).
- P-3: Ator por parâmetro, com variável de ambiente como padrão e, no MCP, a identificação do
  cliente (RN-22).
- P-6 (2026-11-28): CA-20 revisado para aceitar tokens até 25% acima do protótipo, mantendo o
  acerto. O benchmark continua medindo a cada mudança no servidor MCP.
- P-4: Meta mantida: 10 mil registros, menos de 500 ms (CA-21).
- P-5: Expiração com data, hora e fuso obrigatório (RN-24).
- P-2: Testado no GNU recutils 1.9 (ver [anexos/p2-descritores-recutils.md](anexos/p2-descritores-recutils.md)):
  descritores desconhecidos com nome em letras, dígitos e `_` são aceitos pelo `recfix` e
  preservados pelo `recins`; com hífen, o arquivo é rejeitado. Os recursos de agente usam
  descritores com prefixo `%agentrec_` só para declarar a semântica (qual campo é a expiração,
  qual é a substituição) e guardam os valores em campos comuns, tipados com `%type` padrão
  (RN-2, RN-32).

## Rastreabilidade

Status em 2026-11-27, depois da revisão independente (tarefa 29). Todos os testes ficam em
`internal/`.

| Regra | Critério | Teste |
|---|---|---|
| RN-1 | CA-1 | `rec/gnu_test.go` › `TestGNUCompat`, `TestGNUValueSemantics`; `rec/rec_test.go` › `TestParseConstructs`, `TestRoundTripFixtures`; `rec/fuzz_test.go` › `FuzzRoundTrip` |
| RN-2 | CA-2 | `ops/ops_test.go` › `TestAgentFieldsGNU`, `TestAllowedGetsProvenance`; `rec/gnu_test.go` › `TestGNUCompat` |
| RN-3, RN-4 | CA-3 | `ops/ops_test.go` › `TestUpdate`, `TestInsertAndCanonical`; `rec/rec_test.go` › `TestCanonicalOnlyDirty`, `TestSetAppendOrdering`, `TestInsertAndRemove` |
| RN-5 | CA-4 | `store/store_test.go` › `TestCRLFPreserved`; `rec/rec_test.go` › `TestLineEndingDetected` |
| RN-6 | CA-5, CA-22, CA-23, CA-24 | `schema/schema_test.go` › `TestCompileDescriptors`, `TestTypeChecks`, `TestValidateInvalidFile`; `ops/ops_test.go` › `TestInsertValidation`, `TestAuto`, `TestRefOnInsert`, `TestQueryFormatsAndSort`, `TestProhibit` |
| RN-7 | CA-6 | `ops/ops_test.go` › `TestOneOfTenViolates`, `TestUpdateRules`, `TestHandEditedInvalidDoesNotBlock` |
| RN-8 | CA-7 | `cli/cli_test.go` › `TestValidateExitCode`; `schema/schema_test.go` › `TestValidateInvalidFile` |
| RN-9 | — | `ops/ops_test.go` › `TestReviewFixes` (arquivo sem descritor aceita campo novo); `schema/schema_test.go` › `TestInference` |
| RN-10 | CA-20 | `cli/cli_test.go` › `TestEndToEnd`; `mcp/server_test.go` › `TestTools`; benchmark `run_phase2 --backend mcp` |
| RN-11 | CA-8 | `ops/ops_test.go` › `TestDescribeMemoria` (conteúdo e tamanho). A contagem de 168 tokens o200k_base foi medida pelo script do benchmark e não é teste automático. |
| RN-12 | CA-9 | `query/query_test.go` › `TestOperators`, `TestCompileErrors`, `TestParseCLI` |
| RN-13, RN-14 | CA-10 | `render/render_test.go` › `TestRecviewRoundTrip`, `TestProjectionAndFormats`; `ops/ops_test.go` › `TestQueryFormatsAndSort` |
| RN-15 | — | `ops/ops_test.go` › `TestTypeRequired`, `TestExpiresAndSupersedes` |
| RN-16 | — | `ops/ops_test.go` › `TestInsertAndCanonical`, `TestInsertValidation` |
| RN-17 | CA-11 | `ops/ops_test.go` › `TestAppendCreatesList`, `TestUpdateRules`; `mcp/server_test.go` › `TestTools`; `cli/cli_test.go` › `TestEndToEnd` (`--set` com `--unset`) |
| RN-18 | CA-12 | `ops/ops_test.go` › `TestUpdateRules`; `cli/cli_test.go` › `TestEndToEnd` |
| RN-19 | — | `ops/ops_test.go` › `TestUpdate`, `TestDelete`, `TestReviewFixes` (aviso de registros ocultos) |
| RN-20 | CA-13 | `ops/ops_test.go` › `TestTypeRequired`, `TestReviewFixes` (`(untyped records)`) |
| RN-21 | — | Mensagens verificadas em `ops/ops_test.go`, `query/query_test.go` e `cli/cli_test.go` |
| RN-22, RN-23 | CA-14 | `ops/ops_test.go` › `TestInsertAndCanonical`, `TestInsertValidation`; `agent/agent_test.go` › `TestStampAndActive`; `mcp/server_test.go` › `TestTools`; `schema/schema_test.go` › `TestHandEditedValidPasses` |
| RN-24 | CA-15 | `ops/ops_test.go` › `TestExpiresAndSupersedes`; `agent/agent_test.go` › `TestStampAndActive` |
| RN-25, RN-26 | CA-16 | `ops/ops_test.go` › `TestExpiresAndSupersedes`, `TestReviewFixes`; `schema/schema_test.go` › `TestSupersedes` |
| RN-27 | CA-17 | `mcp/server_test.go` › `TestTools` |
| RN-28 | — | `store/store_test.go` › `TestInterruptedWriteKeepsOriginal` |
| RN-29 | CA-18 | `store/store_test.go` › `TestLockTimeout`, `TestConcurrentInserts`; `cli/cli_test.go` › `TestConcurrentProcesses` |
| RN-30 | — | `store/store_test.go` › `TestConflict`. Resta uma janela curta entre a última conferência e o `rename` (limitação do desenho; ver plano). |
| RN-31 | CA-19 | `.github/workflows/ci.yml` (matriz de 3 sistemas, ainda não executada por falta de repositório remoto); `goreleaser build` com 6 binários; testes de ponta a ponta com o binário de release; o `.exe` foi executado no Windows via WSL |
| RN-32 | — | `schema/schema_test.go` › `TestCompileDescriptors`; `agent/agent_test.go` › `TestStampAndActive` |
| desempenho | CA-21 | `cli/perf_test.go` › `TestPerformance10k`; `ops/bench_test.go` › `BenchmarkQuery10k`, `BenchmarkUpdate10k` |

Pendências: o CA-19 depende da primeira execução do CI no GitHub. O CA-20 foi atendido depois
da revisão do critério (P-6).
