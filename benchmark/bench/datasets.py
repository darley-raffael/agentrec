"""Geradores determinísticos de datasets sintéticos para os 5 casos de uso.

Cada dataset é (nome_do_tipo, lista_de_registros). Um registro é um dict;
campos ausentes são omitidos (não None), como aconteceria em JSON real.
"""

import random
from datetime import date, timedelta

SUJ = [
    "O serviço de pagamentos", "A API de clientes", "O usuário", "O time de dados",
    "O agente de suporte", "O módulo de autenticação", "A fila de eventos",
    "O banco principal", "O cálculo de prêmio", "O portal do corretor",
]
VERB = [
    "usa", "depende de", "precisa de", "evita", "prefere", "migrou para",
    "foi configurado com", "não suporta", "exige", "deixou de usar",
]
OBJ = [
    "PostgreSQL 16", "cache em Redis", "respostas curtas em pt-br",
    "retries com backoff exponencial", "tokens JWT de 15 minutos",
    "logs estruturados em JSON", "deploy às sextas", "Go 1.23",
    "testes de integração no CI", "nomes de branch com prefixo feat/",
    "valores monetários com duas casas decimais", "datas no formato ISO 8601",
]
CTX = [
    "desde a migração de março", "por exigência do time de segurança",
    "conforme combinado na reunião de planejamento",
    "para reduzir custo de infraestrutura", "", "", "",
]
NOMES = ["ana", "bruno", "carla", "diego", "elisa", "agente"]
PESSOAS = [
    "Maria Souza", "João Pereira", "Ana Lima", "Carlos Alves", "Beatriz Rocha",
    "Pedro Gomes", "Juliana Costa", "Rafael Martins",
]
ACOES = ["Implementar", "Revisar", "Corrigir", "Documentar", "Migrar", "Testar"]
ALVOS = [
    "endpoint de login", "fila de reprocessamento", "cálculo de franquia",
    "relatório de sinistros", "integração com corretoras", "cache de cotações",
    "validação de CPF", "exportação para CSV",
]
TERMO_A = ["Taxa", "Índice", "Prazo", "Limite", "Fluxo", "Registro", "Cadastro", "Saldo"]
TERMO_B = [
    "de carência", "de renovação", "de sinistro", "de cobertura", "de franquia",
    "de reembolso", "de apólice", "de indenização", "de vigência", "de resgate",
]
TERMO_C = ["", " anual", " mensal"]
TAGS = ["infra", "segurança", "preferência", "decisão", "produto", "dados"]
BASE = date(2026, 1, 1)


def _frase(r: random.Random) -> str:
    ctx = r.choice(CTX)
    return f"{r.choice(SUJ)} {r.choice(VERB)} {r.choice(OBJ)}{' ' + ctx if ctx else ''}."


def _data(r: random.Random) -> str:
    return (BASE + timedelta(days=r.randint(0, 330))).isoformat()


def memoria_record(r: random.Random, i: int) -> dict:
    texto = _frase(r)
    if r.random() < 0.2:
        texto += "\n" + _frase(r)
    rec = {
        "Id": f"f{i}",
        "Texto": texto,
        "Fonte": r.choice(["usuario", "agente", "ferramenta"]),
        "Confianca": r.choice(["alta", "media", "baixa"]),
        "Criado": _data(r),
    }
    if r.random() < 0.6:
        rec["Tags"] = r.sample(TAGS, r.randint(1, 3))
    if i > 3 and r.random() < 0.15:
        rec["Substitui"] = f"f{r.randint(1, i - 1)}"
    return rec


def tarefas_record(r: random.Random, i: int) -> dict:
    rec = {
        "Id": f"t{i}",
        "Titulo": f"{r.choice(ACOES)} {r.choice(ALVOS)}",
        "Status": r.choice(["pendente", "em_andamento", "bloqueada", "concluida"]),
        "Responsavel": r.choice(NOMES),
        "Prioridade": r.choice(["alta", "media", "baixa"]),
    }
    if i > 1 and r.random() < 0.5:
        rec["Depende"] = [f"t{d}" for d in sorted(r.sample(range(1, i), min(i - 1, r.randint(1, 2))))]
    if r.random() < 0.5:
        rec["Descricao"] = _frase(r) + "\n" + _frase(r)
    if r.random() < 0.4:
        rec["Prazo"] = _data(r)
    return rec


_TERMOS = [f"{a} {b}{c}" for c in TERMO_C for a in TERMO_A for b in TERMO_B]


def glossario_record(r: random.Random, i: int) -> dict:
    termo = _TERMOS[(i - 1) % len(_TERMOS)]
    rec = {
        "Id": f"g{i}",
        "Termo": termo,
        "Definicao": f"{termo} é o valor usado quando {_frase(r).lower()} "
                     f"Na prática, {_frase(r).lower()}",
    }
    if r.random() < 0.5:
        rec["Sinonimos"] = r.sample(_TERMOS, r.randint(1, 2))
    if i > 1 and r.random() < 0.3:
        rec["Ver"] = f"g{r.randint(1, i - 1)}"
    return rec


def _valor_extraido(r: random.Random, campo: str) -> str:
    if campo == "cpf":
        d = [r.randint(0, 9) for _ in range(11)]
        return f"{d[0]}{d[1]}{d[2]}.{d[3]}{d[4]}{d[5]}.{d[6]}{d[7]}{d[8]}-{d[9]}{d[10]}"
    if campo == "nome_segurado":
        return r.choice(PESSOAS)
    if campo == "valor_premio":
        s = f"{r.randint(10000, 999999) / 100:,.2f}"
        return "R$ " + s.translate(str.maketrans(",.", ".,"))
    if campo in ("data_inicio", "data_fim"):
        return _data(r)
    return r.choice(["Incêndio", "Roubo e furto", "Danos elétricos", "Responsabilidade civil"])


def saida_record(r: random.Random, i: int) -> dict:
    campo = r.choice(["cpf", "nome_segurado", "valor_premio", "data_inicio", "data_fim", "cobertura"])
    return {
        "Id": f"e{i}",
        "Documento": f"apolice-{r.randint(1, 60):04d}.pdf",
        "Campo": campo,
        "Valor": _valor_extraido(r, campo),
        "Pagina": r.randint(1, 12),
        "Confianca": round(r.uniform(0.6, 0.99), 2),
    }


def config_record(r: random.Random, i: int) -> dict:
    nome = f"{r.choice(['api', 'worker', 'gateway', 'scheduler'])}-{i}"
    opcoes = {"timeout_ms": r.choice([500, 1000, 3000, 5000]), "retries": r.randint(0, 5)}
    if r.random() < 0.4:
        opcoes["pool"] = r.choice([5, 10, 20])
    rec = {
        "Id": f"s{i}",
        "Nome": nome,
        "Ambiente": r.choice(["dev", "hml", "prod"]),
        "Host": f"{nome}.interno.local",
        "Porta": r.choice([8080, 8443, 9000, 5432]),
        "Habilitado": r.random() < 0.8,
        "Opcoes": opcoes,
    }
    if r.random() < 0.5:
        rec["Tags"] = r.sample(TAGS, r.randint(1, 2))
    return rec


# nome do dataset -> (tipo do registro, gerador, campo alterado no teste de diff)
DATASETS = {
    "memoria": ("Fato", memoria_record, "Confianca"),
    "tarefas": ("Tarefa", tarefas_record, "Status"),
    "glossario": ("Termo", glossario_record, "Definicao"),
    "saida": ("Extracao", saida_record, "Valor"),
    "config": ("Servico", config_record, "Porta"),
}
SIZES = {"P": 10, "M": 50, "G": 200}


def generate(name: str, n: int, seed: int = 42) -> tuple[str, list[dict]]:
    tipo, gen, _ = DATASETS[name]
    r = random.Random(f"{name}-{seed}")
    return tipo, [gen(r, i) for i in range(1, n + 1)]
