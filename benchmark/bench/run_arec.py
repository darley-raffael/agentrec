"""Formato próprio (.arec) contra o recfile da 0.3: tokens e tamanho de diff
(spec formato-proprio, CA-17). Mesmos datasets e alterações da fase 0.

Uso: uv run python -m bench.run_arec [arquivos .rec e .arec do piloto...]
Saída: results/phase0-arec.md
"""

import sys
from pathlib import Path

import tiktoken

from .datasets import DATASETS, SIZES, generate
from .formats import to_arec, to_rec
from .run_phase0 import apply_ops, diff_lines

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "results"
FMTS = {"rec": to_rec, "arec": to_arec}


def main() -> None:
    enc = tiktoken.get_encoding("o200k_base")
    out = ["# Fase 0 — .arec contra .rec", "",
           "Tokens (o200k_base) e linhas alteradas no diff (5 alterações, 3 inserções, 2 remoções),",
           "nos datasets da fase 0. Variação do .arec em relação ao .rec entre parênteses.", "",
           "| dataset | tamanho | tokens rec | tokens arec | diff rec | diff arec |",
           "|---|---|---:|---:|---:|---:|"]
    worse = []
    for name in DATASETS:
        for size, n in SIZES.items():
            tipo, recs = generate(name, n)
            after = apply_ops(name, recs)
            row = {}
            for fmt, fn in FMTS.items():
                text = fn(tipo, recs)
                row[fmt] = (len(enc.encode(text)), diff_lines(text, fn(tipo, after)))
            (tr, dr), (ta, da) = row["rec"], row["arec"]
            if da > dr:
                worse.append(f"{name}/{size}")
            out.append(f"| {name} | {size} | {tr} | {ta} ({(ta - tr) / tr:+.0%}) | {dr} | {da} ({da - dr:+d}) |")
    out += ["", "Diff maior no .arec: " + (", ".join(worse) if worse else "nenhum."), ""]
    pilot = sys.argv[1:]
    if pilot:
        out += ["## Arquivos do piloto", "", "| arquivo | tokens | linhas |", "|---|---:|---:|"]
        for p in pilot:
            text = Path(p).read_text(encoding="utf-8")
            out.append(f"| {Path(p).name} | {len(enc.encode(text))} | {text.count(chr(10))} |")
        out.append("")
    report = "\n".join(out)
    (OUT / "phase0-arec.md").write_text(report, encoding="utf-8")
    print(report)


if __name__ == "__main__":
    main()
