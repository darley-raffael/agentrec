"""Serializadores: o mesmo (tipo, registros) em cada formato comparado.

- json        JSON indentado (como costuma ir para arquivos e prompts)
- json_min    JSON minificado
- yaml        YAML em bloco
- csv         CSV (listas unidas por ';', objetos aninhados achatados)
- markdown    uma seção por registro com bullets (estilo arquivo de memória)
- toon        TOON 4.4 via pacote oficial toon-format (to_toon é o encoder antigo, mantido p/ conferência)
- rec         armazenamento canônico até a 0.3 (superset de recfile)
- arec        formato próprio a partir da 0.4 (spec formato-proprio)
- recview     visão compacta proposta para o contexto (tabular, '|' como separador)
"""

import csv
import io
import json

import toon_format
import yaml


# ---------- utilitários ----------

def flatten(rec: dict) -> dict:
    """Achata um nível de objetos aninhados: Opcoes.timeout -> Opcoes_timeout."""
    out = {}
    for k, v in rec.items():
        if isinstance(v, dict):
            for k2, v2 in v.items():
                out[f"{k}_{k2}"] = v2
        else:
            out[k] = v
    return out


def columns(recs: list[dict]) -> list[str]:
    cols: list[str] = []
    for r in recs:
        for k in r:
            if k not in cols:
                cols.append(k)
    return cols


def scalar(v) -> str:
    if isinstance(v, bool):
        return "true" if v else "false"
    return str(v)


# ---------- formatos existentes ----------

def to_json(tipo, recs):
    return json.dumps({tipo: recs}, ensure_ascii=False, indent=2)


def to_json_min(tipo, recs):
    return json.dumps({tipo: recs}, ensure_ascii=False, separators=(",", ":"))


def to_yaml(tipo, recs):
    return yaml.safe_dump({tipo: recs}, allow_unicode=True, sort_keys=False, width=1000)


def to_csv(tipo, recs):
    flat = [flatten(r) for r in recs]
    cols = columns(flat)
    buf = io.StringIO()
    w = csv.writer(buf, lineterminator="\n")
    w.writerow(cols)
    for r in flat:
        w.writerow([";".join(map(scalar, r[c])) if isinstance(r.get(c), list)
                    else scalar(r[c]) if c in r else "" for c in cols])
    return buf.getvalue()


def to_markdown(tipo, recs):
    lines = [f"# {tipo}", ""]
    for r in recs:
        lines.append(f"## {r['Id']}")
        for k, v in r.items():
            if k == "Id":
                continue
            if isinstance(v, dict):
                lines.append(f"- {k}:")
                lines += [f"  - {k2}: {scalar(v2)}" for k2, v2 in v.items()]
            elif isinstance(v, list):
                lines.append(f"- {k}: {', '.join(map(scalar, v))}")
            else:
                first, *rest = scalar(v).split("\n")
                lines.append(f"- {k}: {first}")
                lines += [f"  {x}" for x in rest]
        lines.append("")
    return "\n".join(lines)


# ---------- TOON ----------

_TOON_SPECIAL = set(',:"\\\n[]{}#')


def _toon_str(v) -> str:
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, (int, float)):
        return str(v)
    s = str(v)
    needs = (
        s == "" or s != s.strip() or s.startswith("-")
        or any(c in _TOON_SPECIAL for c in s)
        or s in ("true", "false", "null") or _looks_number(s)
    )
    if not needs:
        return s
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n") + '"'


def _looks_number(s: str) -> bool:
    try:
        float(s)
        return True
    except ValueError:
        return False


def _toon_fields(rec: dict, indent: int, first_prefix: str = "") -> list[str]:
    pad = " " * indent
    out = []
    for idx, (k, v) in enumerate(rec.items()):
        p = first_prefix if idx == 0 and first_prefix else pad
        if isinstance(v, dict):
            out.append(f"{p}{k}:")
            out += _toon_fields(v, indent + 2)
        elif isinstance(v, list):
            out.append(f"{p}{k}[{len(v)}]: {','.join(map(_toon_str, v))}")
        else:
            out.append(f"{p}{k}: {_toon_str(v)}")
    return out


def to_toon(tipo, recs):
    cols = columns(recs)
    uniform = all(list(r) == cols for r in recs) and all(
        not isinstance(v, (dict, list)) for r in recs for v in r.values())
    if uniform:
        lines = [f"{tipo}[{len(recs)}]{{{','.join(cols)}}}:"]
        lines += ["  " + ",".join(_toon_str(r[c]) for c in cols) for r in recs]
        return "\n".join(lines) + "\n"
    lines = [f"{tipo}[{len(recs)}]:"]
    for r in recs:
        lines += _toon_fields(r, 4, first_prefix="  - ")
    return "\n".join(lines) + "\n"


# ---------- formatos propostos ----------

def to_rec(tipo, recs):
    """Armazenamento canônico: recfile, com listas como campos repetidos,
    texto multilinha com continuação '+ ' e objetos achatados."""
    lines = [f"%rec: {tipo}", "%key: Id", ""]
    for r in recs:
        for k, v in flatten(r).items():
            for item in (v if isinstance(v, list) else [v]):
                first, *rest = scalar(item).split("\n")
                lines.append(f"{k}: {first}")
                lines += [f"+ {x}" for x in rest]
        lines.append("")
    return "\n".join(lines)


def to_arec(tipo, recs):
    """Formato próprio (.arec): listas sempre em bloco ('- item'), texto
    multilinha em bloco '|' e objetos achatados."""
    lines = ["%agentrec 1", f"%type {tipo}", "%key Id", ""]
    for r in recs:
        for k, v in flatten(r).items():
            if isinstance(v, list):
                lines.append(f"{k}:")
                lines += [f"  - {scalar(x)}" for x in v]
                continue
            text = scalar(v)
            if "\n" in text:
                lines.append(f"{k}: |")
                lines += [f"  {x}" if x else "" for x in text.split("\n")]
            else:
                lines.append(f"{k}: {text}")
        lines.append("")
    return "\n".join(lines)


def _rv_escape(v) -> str:
    if isinstance(v, list):
        return ";".join(_rv_escape(x) for x in v)
    return scalar(v).replace("\\", "\\\\").replace("|", "\\|").replace("\n", "\\n")


def to_recview(tipo, recs):
    """Visão compacta para o contexto: cabeçalho com campos, uma linha por
    registro, '|' como separador, campos ausentes vazios, sem aspas."""
    flat = [flatten(r) for r in recs]
    cols = columns(flat)
    lines = [f"{tipo}[{len(recs)}]{{{'|'.join(cols)}}}"]
    lines += ["|".join(_rv_escape(r[c]) if c in r else "" for c in cols) for r in flat]
    return "\n".join(lines) + "\n"


FORMATS = {
    "json": to_json,
    "json_min": to_json_min,
    "yaml": to_yaml,
    "csv": to_csv,
    "markdown": to_markdown,
    "toon": lambda tipo, recs: toon_format.dumps({tipo: recs}) + "\n",  # TOON 4.4 oficial
    "rec": to_rec,
    "recview": to_recview,
}
EXT = {"json": "json", "json_min": "min.json", "yaml": "yaml", "csv": "csv",
       "markdown": "md", "toon": "toon", "rec": "rec", "recview": "recview.txt"}
