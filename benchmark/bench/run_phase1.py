"""Fase 1: H2 (precisão de leitura por formato).

Uso:
  uv run python -m bench.run_phase1 --estimate          # só calcula custo
  uv run python -m bench.run_phase1 --limit 4           # teste rápido
  uv run python -m bench.run_phase1                     # rodada completa

As respostas ficam em results/phase1_raw.jsonl; reexecuções pulam o que já foi
respondido, então dá para interromper e continuar.
"""

import argparse
import json
import os
import threading
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import tiktoken

from .datasets import DATASETS, SIZES, generate
from .formats import FORMATS
from .questions import is_correct, make_questions

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "results"
RAW = OUT / "phase1_raw.jsonl"
MODELS = ["gpt-4.1", "gpt-4.1-mini"]
TESTED = ["json", "yaml", "csv", "markdown", "toon", "rec", "recview"]
# US$ por milhão de tokens: (entrada, entrada em cache, saída). Confira na página de preços.
PRICES = {"gpt-4.1": (2.00, 0.50, 8.00), "gpt-4.1-mini": (0.40, 0.10, 1.60)}

DESCR = {
    "json": "JSON",
    "yaml": "YAML",
    "csv": "CSV (listas separadas por ';'; objetos aninhados achatados como Pai_filho)",
    "markdown": "Markdown (uma seção ## por registro, com o Id no título)",
    "toon": "TOON (Token-Oriented Object Notation)",
    "rec": "recfile (GNU recutils): registros separados por linha em branco; campo repetido = lista; "
           "linha iniciada por '+ ' continua o valor anterior; objetos aninhados achatados como Pai_filho",
    "recview": "tabela compacta: a primeira linha é Tipo[quantidade]{campos separados por |}; cada linha "
               "seguinte é um registro; campo vazio = ausente; listas separadas por ';'; \\n = quebra de "
               "linha; \\| = barra literal; objetos aninhados achatados como Pai_filho",
}
SYSTEM = ("Você responde perguntas sobre um conjunto de dados usando apenas os dados fornecidos. "
          "Responda somente com JSON no formato {\"resposta\": <valor>}. Use número inteiro para "
          "contagens, true/false para sim/não, array de strings para listas e o valor exato do campo "
          "para consultas.")


def build_jobs(size: str, limit: int | None):
    jobs = []
    for name in DATASETS:
        tipo, recs = generate(name, SIZES[size])
        qs = make_questions(name, recs)[:limit]
        for fmt in TESTED:
            data = FORMATS[fmt](tipo, recs)
            user_prefix = f"Dados em formato {DESCR[fmt]}:\n\n{data}\n\nPergunta: "
            for q in qs:
                for model in MODELS:
                    jobs.append({"model": model, "dataset": name, "format": fmt, "size": size,
                                 "qid": q["id"], "kind": q["kind"], "question": q["question"],
                                 "expected": q["answer"], "prompt": user_prefix + q["question"]})
    return jobs


def estimate(jobs) -> None:
    enc = tiktoken.get_encoding("o200k_base")
    sys_t = len(enc.encode(SYSTEM))
    per_model = defaultdict(lambda: [0, 0])
    for j in jobs:
        per_model[j["model"]][0] += len(enc.encode(j["prompt"])) + sys_t + 10
        per_model[j["model"]][1] += 20
    total = 0.0
    for m, (tin, tout) in per_model.items():
        pin, _, pout = PRICES[m]
        c = tin / 1e6 * pin + tout / 1e6 * pout
        total += c
        print(f"{m}: {sum(1 for j in jobs if j['model'] == m)} chamadas, "
              f"{tin / 1e6:.2f}M tokens de entrada -> US$ {c:.2f} (sem desconto de cache)")
    print(f"Total estimado: até US$ {total:.2f} (o cache de prompt da OpenAI deve reduzir isso)")


def done_keys() -> set:
    if not RAW.exists():
        return set()
    return {(d["model"], d["format"], d["size"], d["qid"])
            for d in map(json.loads, RAW.read_text().splitlines()) if "got" in d}


def run(jobs, workers: int) -> None:
    from openai import OpenAI
    client = OpenAI()
    lock = threading.Lock()
    done = done_keys()
    todo = [j for j in jobs if (j["model"], j["format"], j["size"], j["qid"]) not in done]
    print(f"{len(todo)} chamadas pendentes ({len(jobs) - len(todo)} já feitas)")

    def call(j):
        try:
            resp = client.chat.completions.create(
                model=j["model"], temperature=0, max_tokens=300,
                response_format={"type": "json_object"},
                messages=[{"role": "system", "content": SYSTEM}, {"role": "user", "content": j["prompt"]}],
            )
            txt = resp.choices[0].message.content
            try:
                got = json.loads(txt).get("resposta")
            except (json.JSONDecodeError, AttributeError):
                got = txt
            u = resp.usage
            cached = getattr(getattr(u, "prompt_tokens_details", None), "cached_tokens", 0) or 0
            row = {k: v for k, v in j.items() if k != "prompt"}
            row.update(got=got, correct=is_correct(j["expected"], got),
                       in_tokens=u.prompt_tokens, cached_tokens=cached, out_tokens=u.completion_tokens)
        except Exception as e:  # registra e segue; reexecutar tenta de novo
            print(f"erro {j['model']} {j['qid']} {j['format']}: {e}")
            return
        with lock, RAW.open("a") as f:
            f.write(json.dumps(row, ensure_ascii=False) + "\n")

    with ThreadPoolExecutor(workers) as ex:
        list(ex.map(call, todo))


def report(size: str) -> str:
    rows = [d for d in map(json.loads, RAW.read_text().splitlines()) if d["size"] == size]
    # recorrige com o gabarito atual (as perguntas são determinísticas)
    gabarito = {q["id"]: q["answer"] for name in DATASETS
                for q in make_questions(name, generate(name, SIZES[size])[1])}
    for d in rows:
        d["expected"] = gabarito[d["qid"]]
        d["correct"] = is_correct(d["expected"], d["got"])
    acc = defaultdict(lambda: [0, 0])
    for d in rows:
        for key in [(d["model"], d["format"]), (d["model"], d["format"], d["kind"]),
                    (d["model"], d["format"], "#" + d["dataset"])]:
            acc[key][0] += d["correct"]
            acc[key][1] += 1
    pct = lambda k: f"{acc[k][0] / acc[k][1]:.0%}" if acc[k][1] else "—"
    kinds = sorted({d["kind"] for d in rows})
    out = [f"# Fase 1 — precisão de leitura (tamanho {size})", ""]
    for m in MODELS:
        out += [f"## {m}", "", "| formato | geral | " + " | ".join(kinds) + " | " +
                " | ".join(DATASETS) + " |", "|---|" + "---:|" * (1 + len(kinds) + len(DATASETS))]
        for f in TESTED:
            out.append(f"| {f} | **{pct((m, f))}** | " + " | ".join(pct((m, f, k)) for k in kinds) +
                       " | " + " | ".join(pct((m, f, '#' + d)) for d in DATASETS) + " |")
        out.append("")
    cost = 0.0
    for d in rows:
        pin, pc, pout = PRICES[d["model"]]
        cost += ((d["in_tokens"] - d["cached_tokens"]) * pin + d["cached_tokens"] * pc
                 + d["out_tokens"] * pout) / 1e6
    out += [f"Chamadas: {len(rows)} · custo real aproximado: US$ {cost:.2f}", ""]
    return "\n".join(out)


def load_key() -> None:
    # alternativa a exportar a variável: OPENAI_API_KEY=... em benchmark/.env ou na raiz do projeto
    env = next((p for p in (ROOT / ".env", ROOT.parent / ".env") if p.exists()), None)
    if not os.environ.get("OPENAI_API_KEY") and env:
        for line in env.read_text().splitlines():
            k, _, v = line.partition("=")
            if k.strip() == "OPENAI_API_KEY":
                os.environ["OPENAI_API_KEY"] = v.strip().strip('"\'')
    if not os.environ.get("OPENAI_API_KEY"):
        raise SystemExit("OPENAI_API_KEY não definida")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--size", default="M", choices=list(SIZES))
    ap.add_argument("--limit", type=int, help="perguntas por dataset (teste rápido)")
    ap.add_argument("--estimate", action="store_true")
    ap.add_argument("--workers", type=int, default=8)
    a = ap.parse_args()
    jobs = build_jobs(a.size, a.limit)
    estimate(jobs)
    if a.estimate:
        return
    load_key()
    OUT.mkdir(exist_ok=True)
    run(jobs, a.workers)
    text = report(a.size)
    (OUT / f"phase1_{a.size}.md").write_text(text, encoding="utf-8")
    print(text)


if __name__ == "__main__":
    main()
