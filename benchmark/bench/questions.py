"""Perguntas com resposta conhecida, geradas a partir dos registros (H2).

Tipos: lookup, contagem, filtro com duas condições, campo ausente, tamanho de
lista, relação entre registros (2 saltos) e busca em texto multilinha.
"""

import random
import re

# Por dataset: campos para lookup, campos categóricos, opcionais, listas,
# referência (campo_ref, campo_alvo) e campo de texto livre.
SPEC = {
    "memoria": dict(lookup=["Fonte", "Confianca", "Criado"], cat=["Fonte", "Confianca"],
                    opt=["Tags", "Substitui"], lists=["Tags"], ref=("Substitui", "Fonte"), text="Texto"),
    "tarefas": dict(lookup=["Status", "Responsavel", "Prioridade", "Prazo", "Titulo"],
                    cat=["Status", "Responsavel", "Prioridade"], opt=["Descricao", "Prazo", "Depende"],
                    lists=["Depende"], ref=("Depende", "Status"), text="Descricao"),
    "glossario": dict(lookup=["Termo", "Ver"], cat=[], opt=["Sinonimos", "Ver"],
                      lists=["Sinonimos"], ref=("Ver", "Termo"), text="Definicao"),
    "saida": dict(lookup=["Documento", "Valor", "Pagina", "Confianca"], cat=["Campo", "Pagina"],
                  opt=[], lists=[], ref=None, text=None),
    "config": dict(lookup=["Host", "Porta", "Ambiente", "Opcoes.timeout_ms", "Opcoes.retries"],
                   cat=["Ambiente", "Habilitado", "Porta"], opt=["Tags", "Opcoes.pool"],
                   lists=["Tags"], ref=None, text=None),
}
PALAVRAS = ["Redis", "PostgreSQL", "JWT", "backoff", "CI", "segurança", "planejamento", "ISO"]
PER_DATASET = 16


def get(rec: dict, path: str):
    cur = rec
    for p in path.split("."):
        if not isinstance(cur, dict) or p not in cur:
            return None
        cur = cur[p]
    return cur


def label(path: str) -> str:
    if "." in path:
        pai, filho = path.split(".")
        return f"{filho} (dentro de {pai})"
    return path


def fmt_val(v) -> str:
    if isinstance(v, bool):
        return "true" if v else "false"
    return str(v)


def make_questions(name: str, recs: list[dict], seed: int = 1) -> list[dict]:
    r = random.Random(f"q-{name}-{seed}")
    s = SPEC[name]
    by_id = {x["Id"]: x for x in recs}
    qs: list[dict] = []

    def add(kind, q, a):
        qs.append({"id": f"{name}-{len(qs) + 1}", "kind": kind, "question": q, "answer": a})

    def lookup():
        f = r.choice(s["lookup"])
        rec = r.choice([x for x in recs if get(x, f) is not None])
        add("lookup", f"Qual o valor de {label(f)} no registro {rec['Id']}?", get(rec, f))

    for _ in range(5):
        lookup()
    for _ in range(3 if s["cat"] else 0):
        f = r.choice(s["cat"])
        v = get(r.choice(recs), f)
        add("contagem", f"Quantos registros têm {label(f)} igual a {fmt_val(v)}?",
            sum(1 for x in recs if get(x, f) == v))
    if len(s["cat"]) >= 2:
        for _ in range(2):
            a, b = r.sample(s["cat"], 2)
            base = r.choice(recs)
            va, vb = get(base, a), get(base, b)
            ids = [x["Id"] for x in recs if get(x, a) == va and get(x, b) == vb]
            add("filtro", f"Liste os Ids dos registros com {label(a)} igual a {fmt_val(va)} "
                          f"e {label(b)} igual a {fmt_val(vb)}.", ids)
    for f in r.sample(s["opt"], min(2, len(s["opt"]))):
        add("ausente", f"Quantos registros NÃO possuem o campo {label(f)}?",
            sum(1 for x in recs if get(x, f) is None))
    for _ in range(2 if s["lists"] else 0):
        f = s["lists"][0]
        rec = r.choice(recs)
        add("lista", f"Quantos itens há em {f} no registro {rec['Id']}? (0 se o campo não existir)",
            len(get(rec, f) or []))
    if s["ref"]:
        ref, alvo = s["ref"]
        cands = [x for x in recs if get(x, ref)]
        for rec in r.sample(cands, min(2, len(cands))):
            v = get(rec, ref)
            alvo_id = v[0] if isinstance(v, list) else v
            primeiro = " (o primeiro listado)" if isinstance(v, list) else ""
            add("relacao", f"O registro {rec['Id']} referencia outro registro no campo {ref}{primeiro}. "
                           f"Qual o valor de {alvo} desse registro referenciado?", get(by_id[alvo_id], alvo))
    if s["text"]:
        cands = [x for x in recs if get(x, s["text"])]
        for _ in range(2):
            rec = r.choice(cands)
            w = r.choice(PALAVRAS)
            add("texto", f"O campo {s['text']} do registro {rec['Id']} contém a palavra \"{w}\"? (true/false)",
                bool(re.search(rf"\b{re.escape(w)}\b", get(rec, s["text"]), re.IGNORECASE)))
    while len(qs) < PER_DATASET:
        lookup()
    return qs


# ---------- correção ----------

def _norm(x):
    if isinstance(x, bool):
        return "true" if x else "false"
    if isinstance(x, list):
        return sorted(_norm(i) for i in x)
    s = str(x).strip().casefold().strip('"').rstrip(".")
    if s in ("sim", "yes", "verdadeiro"):
        return "true"
    if s in ("não", "nao", "no", "falso"):
        return "false"
    try:
        return repr(float(s))
    except ValueError:
        return s


def is_correct(expected, got) -> bool:
    if isinstance(expected, list) and not isinstance(got, list):
        got = [g.strip() for g in str(got).split(",") if g.strip()]
    return _norm(expected) == _norm(got)
