"""Fase 0 (offline): H1 (tokens) e H4 (tamanho de diff).

Uso: uv run python -m bench.run_phase0
Saída: results/phase0.md, results/phase0.json e results/samples/
"""

import copy
import difflib
import json
import random
from pathlib import Path

import tiktoken

from .datasets import DATASETS, SIZES, generate
from .formats import EXT, FORMATS

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "results"
ENCODINGS = ["o200k_base", "cl100k_base"]  # GPT-4o/4.1/5 e GPT-4/3.5
BASELINE = "json"


def apply_ops(name: str, recs: list[dict], seed: int = 7) -> list[dict]:
    """5 alterações de campo, 3 inserções no fim, 2 remoções."""
    _, gen, campo = DATASETS[name]
    r = random.Random(f"ops-{name}-{seed}")
    recs = copy.deepcopy(recs)
    for idx in r.sample(range(len(recs)), min(5, len(recs))):
        novo = gen(r, idx + 1)[campo]
        recs[idx][campo] = novo
    n = len(recs)
    recs += [gen(r, n + k) for k in range(1, 4)]
    for idx in sorted(r.sample(range(n), 2), reverse=True):
        del recs[idx]
    return recs


def diff_lines(a: str, b: str) -> int:
    d = difflib.unified_diff(a.splitlines(), b.splitlines(), lineterm="", n=0)
    return sum(1 for l in d if l[:1] in "+-" and not l.startswith(("+++", "---")))


def main() -> None:
    encs = {e: tiktoken.get_encoding(e) for e in ENCODINGS}
    (OUT / "samples").mkdir(parents=True, exist_ok=True)
    results = []

    for name in DATASETS:
        for size, n in SIZES.items():
            tipo, recs = generate(name, n)
            after = apply_ops(name, recs)
            for fmt, fn in FORMATS.items():
                text = fn(tipo, recs)
                row = {"dataset": name, "size": size, "n": n, "format": fmt,
                       "bytes": len(text.encode()), "lines": text.count("\n") + 1,
                       "diff_lines": diff_lines(text, fn(tipo, after))}
                for e, enc in encs.items():
                    row[e] = len(enc.encode(text))
                results.append(row)
                if size == "P":
                    (OUT / "samples" / f"{name}.{EXT[fmt]}").write_text(text, encoding="utf-8")

    (OUT / "phase0.json").write_text(json.dumps(results, indent=2, ensure_ascii=False))
    (OUT / "phase0.md").write_text(report(results), encoding="utf-8")
    print(report(results))


def report(results: list[dict]) -> str:
    fmts = list(FORMATS)
    idx = {(r["dataset"], r["size"], r["format"]): r for r in results}
    out = ["# Fase 0 — resultados", "",
           "## H1 — tokens (o200k_base), tamanho G (200 registros)", "",
           "Valor = tokens; entre parênteses, variação em relação a JSON indentado.", "",
           "| dataset | " + " | ".join(fmts) + " |",
           "|---|" + "---:|" * len(fmts)]
    totals = {f: 0 for f in fmts}
    for name in DATASETS:
        base = idx[(name, "G", BASELINE)]["o200k_base"]
        cells = []
        for f in fmts:
            t = idx[(name, "G", f)]["o200k_base"]
            totals[f] += t
            cells.append(f"{t} ({(t - base) / base:+.0%})")
        out.append(f"| {name} | " + " | ".join(cells) + " |")
    tb = totals[BASELINE]
    out.append("| **total** | " + " | ".join(
        f"**{totals[f]}** ({(totals[f] - tb) / tb:+.0%})" for f in fmts) + " |")

    out += ["", "## H1 — total por tamanho e tokenizer", "",
            "| tamanho | tokenizer | " + " | ".join(fmts) + " |",
            "|---|---|" + "---:|" * len(fmts)]
    for size in SIZES:
        for e in ENCODINGS:
            tot = {f: sum(idx[(d, size, f)][e] for d in DATASETS) for f in fmts}
            out.append(f"| {size} | {e} | " + " | ".join(str(tot[f]) for f in fmts) + " |")

    out += ["", "## H4 — linhas alteradas no diff (tamanho M, 5 alterações + 3 inserções + 2 remoções)", "",
            "| dataset | " + " | ".join(fmts) + " |",
            "|---|" + "---:|" * len(fmts)]
    for name in DATASETS:
        out.append(f"| {name} | " + " | ".join(
            str(idx[(name, "M", f)]["diff_lines"]) for f in fmts) + " |")
    out += ["", "Obs.: json_min é uma linha só, então qualquer mudança gera um diff de 2 linhas ilegível; "
            "o número baixo não indica diff bom.", ""]
    return "\n".join(out)


if __name__ == "__main__":
    main()
