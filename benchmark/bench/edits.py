"""Tarefas de edição com estado final esperado calculado de forma independente."""

import copy
import json
import random

from .datasets import DATASETS, TAGS
from .questions import get

# por dataset: (campo filtro do bulk, campo alterado no bulk) e campo de lista
BULK = {"memoria": ("Fonte", "Confianca"), "tarefas": ("Responsavel", "Status"),
        "saida": ("Campo", "Confianca"), "config": ("Ambiente", "Habilitado")}
LISTA = {"memoria": "Tags", "tarefas": "Depende", "glossario": "Sinonimos", "config": "Tags"}
SET_FIELD = {"memoria": "Texto", "tarefas": "Titulo", "glossario": "Definicao",
             "saida": "Valor", "config": "Opcoes.timeout_ms"}


def _set(rec, path, v):
    parts = path.split(".")
    for p in parts[:-1]:
        rec = rec.setdefault(p, {})
    rec[parts[-1]] = v


def _fmt(v) -> str:
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, list):
        return ", ".join(map(str, v))
    if isinstance(v, dict):
        return "{" + ", ".join(f"{k}={_fmt(x)}" for k, x in v.items()) + "}"
    return str(v)


def make_edits(name: str, recs: list[dict], seed: int = 3) -> list[dict]:
    r = random.Random(f"e-{name}-{seed}")
    _, gen, _ = DATASETS[name]
    tasks = []

    def add(kind, text, after):
        tasks.append({"id": f"{name}-e{len(tasks) + 1}", "kind": kind, "task": text, "expected": after})

    # 1. alterar um campo
    rec = r.choice(recs)
    f = SET_FIELD[name]
    v = get(gen(r, 999), f)
    if isinstance(v, str):
        v = v.replace("\n", " ")
    after = copy.deepcopy(recs)
    _set(next(x for x in after if x["Id"] == rec["Id"]), f, v)
    add("alterar", f"Altere {f} do registro {rec['Id']} para: {_fmt(v)}", after)

    # 2. acrescentar item em lista
    if name in LISTA:
        lf = LISTA[name]
        rec = r.choice(recs)
        item = {"memoria": r.choice(TAGS), "config": r.choice(TAGS), "tarefas": "t1",
                "glossario": "Saldo de resgate"}[name]
        after = copy.deepcopy(recs)
        tgt = next(x for x in after if x["Id"] == rec["Id"])
        tgt[lf] = tgt.get(lf, []) + [item]
        add("lista", f"Acrescente \"{item}\" ao campo {lf} do registro {rec['Id']} "
                     f"(crie o campo se ele não existir).", after)

    # 3. inserir registro
    novo = gen(r, len(recs) + 1)
    for k, val in novo.items():
        if isinstance(val, str):
            novo[k] = val.replace("\n", " ")
    after = copy.deepcopy(recs) + [novo]
    campos = "; ".join(f"{k}: {_fmt(val)}" for k, val in novo.items())
    add("inserir", f"Crie um novo registro com os campos — {campos}", after)

    # 4. remover registro
    rec = r.choice(recs)
    after = [copy.deepcopy(x) for x in recs if x["Id"] != rec["Id"]]
    add("remover", f"Remova o registro {rec['Id']}.", after)

    # 5. alteração em massa
    if name in BULK:
        wf, sf = BULK[name]
        wv = get(r.choice(recs), wf)
        sv = {"Confianca": "baixa" if name == "memoria" else 1.0, "Status": "bloqueada",
              "Habilitado": False}[sf]
        after = copy.deepcopy(recs)
        for x in after:
            if get(x, wf) == wv:
                _set(x, sf, sv)
        add("massa", f"Em todos os registros com {wf} igual a {_fmt(wv)}, altere {sf} para {_fmt(sv)}.", after)
    return tasks


def _canon(v):
    if isinstance(v, dict):
        return {k: _canon(x) for k, x in v.items()}
    if isinstance(v, list):
        return [_canon(x) for x in v]
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, (int, float)):
        return repr(float(v))
    s = str(v).strip()
    try:
        return repr(float(s))
    except ValueError:
        return s


def same_state(expected: list[dict], got: list[dict]) -> bool:
    """Compara por Id, ignorando ordem de registros e de campos; números e textos numéricos equivalem."""
    try:
        a = {x["Id"]: _canon(x) for x in expected}
        b = {str(x["Id"]): _canon(x) for x in got}
    except (KeyError, TypeError):
        return False
    return json.dumps(a, sort_keys=True) == json.dumps(b, sort_keys=True)
