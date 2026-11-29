# Inventário: o que dói em ser superset do GNU recfile

> Levantado em 2026-11-29. Serve de base para a spec `formato-proprio`: cada problema daqui
> precisa ser resolvido, aceito de propósito ou descartado no formato novo.

Fontes: código (`internal/`), doc viva (`docs/agentrec/`), as 9 specs arquivadas, as issues
#1 a #18 e os três arquivos reais do piloto (`canal-curiosidades/canal/dados/`:
`aprendizados.rec`, `canais.rec`, `leituras.rec`).

Legenda da coluna **Origem**:

- **GNU**: imposto pela compatibilidade.
- **Nosso**: limitação do agentrec, que a compatibilidade tornou mais difícil de resolver.
- **Ambos**: as duas coisas.

## Premissa que muda o peso de tudo

A LLM **não lê nem edita o arquivo**. Ela usa as ferramentas e recebe a saída `recview` ou
`json`. O arquivo em disco serve a três leitores:

1. o humano que abre, revisa ou edita à mão;
2. o diff do git;
3. o parser do agentrec.

O benchmark da fase 0 (`benchmark/results/phase0.md`) mediu o recfile com 30% menos tokens que
JSON. Para o agente, porém, o que conta é o `recview` (52% menos), que já é formato nosso e
independe do disco. Por isso a sintaxe do arquivo pode ser escolhida pensando em humano e diff.
A LLM só entra quando o arquivo for lido diretamente, o que hoje não é o caso.

## A. Esquema espalhado e verboso

| # | Problema | Evidência | Origem |
|---|---|---|---|
| A-1 | A informação de **um campo** fica espalhada em vários descritores. Para saber o que é um campo, é preciso juntar linhas de lugares diferentes do cabeçalho. | Em `aprendizados.rec`, o campo `testes` aparece em `%allowed`, `%agentrec_list`, `%agentrec_ref` e `%agentrec_doc`. O campo `status` aparece em `%mandatory`, `%allowed`, `%type` e em seis linhas `%agentrec_doc`. | GNU (um descritor por regra, não por campo) |
| A-2 | Dois namespaces para o mesmo conceito: `%type` e `%agentrec_type`, `%doc` e `%agentrec_doc`, `%type: X rec T` e `%agentrec_ref`. Quem lê precisa saber qual é do GNU e qual é nosso. | `formato.md` (tabela de descritores); listas-e-objetos RN-10 | GNU |
| A-3 | Repetição sem necessidade: um `%type` por campo, mesmo quando vários campos têm o mesmo tipo. | `leituras.rec` tem 12 linhas `%type: X real` seguidas | GNU |
| A-4 | `%allowed` lista **campos**, não valores (o nome engana, e até a spec do MVP entendeu errado e teve de ser revisada). Ele também obriga a listar os campos de proveniência, numa segunda linha `%allowed: Created_by ...`, que o agentrec acrescenta sozinho na primeira escrita. | MVP CA revisado em 2026-11-27; `aprendizados.rec` e `leituras.rec`; `ops.go:429` | GNU |
| A-5 | Os campos aceitos dependem também dos **dados**: um campo é aceito se aparece em algum registro. O esquema real é implícito: apagar o último registro com um campo muda o que é aceito. | `formato.md` › Campos desconhecidos | Nosso |
| A-6 | Regras complexas espremidas numa linha posicional, difíceis de ler e de estender: `%agentrec_ref: campo arquivo Tipo warn`, `%agentrec_derive: Campo Origem regex`, `%agentrec_doc: status.valor texto`. Para a #15 seria preciso inventar `\|` dentro da linha. | Issues #14 e #15; `schema.go` (`agentDescriptor`) | GNU (descritor é uma linha de texto) |
| A-7 | Mudar o esquema é editar descritores à mão, o que contradiz "o agente nunca edita o arquivo". Com o esquema espalhado (A-1), um script de mudança precisa mexer em vários lugares. | Issue #13 | Ambos |

## B. Tipos

| # | Problema | Evidência | Origem |
|---|---|---|---|
| B-1 | **Listas** têm duas formas: campo repetido (o padrão do GNU) e lista numa linha com separador (`%agentrec_list: X ,`). Sem declaração, um campo com um valor e uma lista de um item são indistinguíveis. | Issues #2 e #3; spec listas-e-objetos | GNU |
| B-2 | O tipo dos itens de uma lista numa linha não pode ir em `%type`, porque o GNU confere a linha inteira. Isso gerou o `%agentrec_type` e um erro de esquema específico para esse caso. Ainda assim, `%singular` compara a linha inteira, "como o GNU". | listas-e-objetos RN-10; `schema.go:490-516` | GNU |
| B-3 | `real` só aceita ponto. Dados copiados de ferramentas em pt-br chegam como `72,6`. | Issue #16; `leituras.rec` guarda `72.6`, mas o `obs` de `aprendizados.rec` traz `85,5%` | Ambos |
| B-4 | `int` aceita hexadecimal `0x` e `bool` aceita várias grafias, só porque o GNU aceita. O `import` restringe ao que o GNU aceita. Os tipos `range`, `size`, `field`, `uuid` e `regexp` existem por herança e ninguém os usa. | `types.go:147-160`; `importer.go:326-351` | GNU |
| B-5 | **Datas**: o GNU aceita os formatos do `getdate`. Nós entendemos só ISO, e o resto vira aviso "not checked", não erro. Ou seja, uma data inválida pode passar. | MVP D-10; `formato.md` | GNU |
| B-6 | **Regex** em POSIX ERE (GNU) e em RE2 (Go): o que o RE2 não suporta vira aviso. | MVP D-11 | GNU |
| B-7 | **Referências** com duas sintaxes: interna (`%type: X rec T`) e externa (`%agentrec_ref`). Não há referência a arquivo no disco nem a mais de um destino. | Issues #14 e #15; no piloto, `memoria` aponta para arquivo `.md` e `origem` pode ser um canal ou um estudo | Ambos |
| B-8 | **Objetos aninhados** são achatados em `Pai_filho`, e o `%agentrec_nested` só os remonta na saída JSON. Filtros e escritas usam os nomes achatados. Lista de objetos é impossível. | `formato.md` › Dados aninhados | GNU (formato plano) |
| B-9 | A documentação de valor de `enum` fica longe do `enum`, numa linha por valor (`%agentrec_doc: status.hipotese ...`). | `aprendizados.rec`: seis linhas para documentar `status` | GNU |

## C. Sintaxe do arquivo

| # | Problema | Evidência | Origem |
|---|---|---|---|
| C-1 | **Nomes de campo** limitados a `[a-zA-Z][a-zA-Z0-9_]*`: sem acento, sem hífen. Num projeto em português, o resultado é `licao`, `memoria`, `evidencia`, `compart`. | `rec.go:62`; os três arquivos do piloto | GNU |
| C-2 | **Texto multilinha** com `+ ` no início da linha ou `\` no fim. Um valor não pode ter linha terminando em `\`: a escrita é recusada. | `rec.go:149`, `CheckValue` (`rec.go:256`) | GNU |
| C-3 | **Espaço depois de `:`**: só um espaço é descartado (`A:   x` vale `"  x"`). É correto pelo GNU, mas surpreende quem edita à mão. | MVP D-25 | GNU |
| C-4 | Construções do GNU que o parser e o `describe` precisam carregar sem nunca usá-las: registros sem tipo (`(untyped records)`), descritor remoto (`%rec: Tipo arquivo`), `%constraint`, `%confidential`, `%size`. | `formato.md`; MVP (riscos) | GNU |
| C-5 | Regras de validação que só existem para o GNU: avisar vírgula em `%mandatory: a, b`, recusar um segundo `%sort` e avisar campo derivado em `%mandatory`, porque o GNU o daria por faltando. | 0.3.1 (#12); `schema.go:204-216, 421, 445` | GNU |
| C-6 | Não há como saber, olhando o arquivo, que ele é do agentrec nem de qual versão do formato. Isso impede evoluir o formato com segurança. | — | Nosso |

## D. Proveniência e metadados

| # | Problema | Evidência | Origem |
|---|---|---|---|
| D-1 | A proveniência são **quatro campos comuns** por registro (`Created_by`, `Created_at`, `Updated_by`, `Updated_at`), escolhidos para o GNU conseguir consultá-los. Isso dobra o tamanho de registros pequenos e polui o diff de cada alteração. | `recursos-de-agente.md`; registros do piloto | GNU |
| D-2 | Seis descritores de mapeamento (`%agentrec_created_by`, ..., `%agentrec_supersedes`) existem só para renomear campos padrão. No piloto, nenhum é usado. | `recursos-de-agente.md` | GNU |
| D-3 | Os nomes padrão em inglês e com maiúscula (`Created_by`, `Expires`) ficam ao lado de campos em português e minúscula. | Piloto | Nosso |

## E. Regras de esquema que fazem falta

| # | Problema | Evidência | Origem |
|---|---|---|---|
| E-1 | `%key` aceita **um campo só**. O piloto montou uma chave composta à mão (`C001@13h` = vídeo + idade) e precisou do `%agentrec_derive` para recuperar as partes. | `leituras.rec`; issue #8 | Ambos |
| E-2 | `%sort` é **só ascendente** e único. A ordem descendente fica para a consulta (issue #12). | 0.3.1 | GNU |
| E-3 | As orientações de uso do arquivo ficam em comentário solto: o piloto pôs na primeira linha "Antes de pauta/roteiro/arte: agentrec query ... -w status = testada-falhou". Não há lugar no esquema para "como usar este dado". | `aprendizados.rec`, `canais.rec` (linha 1) | Nosso (observação; talvez não seja problema) |

## F. Custo de manutenção

| # | Problema | Evidência | Origem |
|---|---|---|---|
| F-1 | O CI instala o GNU recutils e baixa o corpus de testes do GNU. Cada recurso novo precisa de um teste "passa no `recfix`". | MVP D-13; CA-12 de consultas-e-referencias; CA-9 de listas-e-objetos | GNU |
| F-2 | O parser preserva, byte a byte, construções que nunca escrevemos (como continuação com `\` e comentários dentro de registros) para poder fazer ida e volta com arquivos de terceiros. | `rec.go` | GNU |
| F-3 | Toda decisão nova começa por "o que o GNU faz com isso?". Nas specs arquivadas há dezenas de menções a GNU ou recfix como restrição de projeto. | `grep -ri "gnu\|recfix" docs/agentrec/specs` | GNU |

## O que funciona e deve ficar

Ninguém reclamou destes pontos, e o benchmark e o piloto os confirmam:

- **Texto puro, um campo por linha, `campo: valor`**: legível, editável à mão, com diff limpo. Na
  fase 0, o rec tem diff de 49 linhas contra 58 do JSON, e o `recview` fica com 13.
- **Registro = bloco separado por linha em branco.**
- **Esquema no próprio arquivo**, autodescritivo. O `describe` e o `validate` dependem disso.
- **Validação em toda escrita**, com tudo ou nada e mensagem dizendo como corrigir.
- **Preservação do que não mudou**: uma escrita só reformata o registro alterado.
- **Recursos para agentes** (proveniência, expiração, substituição, referências, derivados,
  documentação de campo e de valor): os conceitos ficam, só a sintaxe muda.
- **Saídas `recview`, `json`, `table` e `md`**: independem do formato em disco.

## Resumo

- Dos 31 problemas, a grande maioria tem origem GNU ou Ambos. Só A-5, C-6, D-3 e E-3 são
  puramente nossos.
- Os de maior impacto no uso real:
  - **A-1/A-2** (esquema espalhado, dois namespaces);
  - **B-1/B-2** (listas);
  - **B-7** (referências, bloqueia as issues #14 e #15);
  - **C-1** (nomes sem acento);
  - **D-1** (proveniência poluindo registros e diffs);
  - **E-1** (chave composta).
- As issues abertas encaixam no formato novo sem descritores extras:
  - #16 vira regra do tipo decimal;
  - #14 e #15 viram o tipo referência;
  - #13 fica mais simples com o esquema agrupado por campo.

## Perguntas para a spec

1. **Onde fica o esquema?** As opções são no topo do mesmo arquivo (como hoje, mas agrupado por
   campo), num arquivo ao lado (`x.schema`) ou num esquema único para vários arquivos de dados.
2. **Vários tipos por arquivo?** Hoje é permitido, e o piloto usa um tipo por arquivo. Restringir
   a um tipo simplificaria muito (o nome do tipo vira o nome do arquivo).
3. **Proveniência:** continua como campos visíveis em cada registro, vira uma linha compacta
   (`@ criado agent:x 2026-11-28T...`), ou sai para um log ao lado?
4. **Nomes de campo:** liberar acentos e hífen?
5. **Multilinha:** qual sintaxe substitui o `+ ` (bloco indentado, aspas, `|` estilo YAML)?
6. **Extensão:** nome (por exemplo `.arec` ou `.agentrec`) e se o arquivo traz a versão do
   formato no cabeçalho (C-6).
7. **Import de `.rec`:** o `import` passa a ler recfile? Isso daria a migração do piloto de graça.
8. **Validação com LLM:** o benchmark ainda precisa rodar com o formato novo, já que hoje a LLM
   não lê o arquivo (ver a premissa)? Ou basta medir tokens e diff?
