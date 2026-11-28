"""Fase 2: H3 — ferramentas (CLI/MCP) vs. arquivo no contexto.

Modos:
  tools_read   perguntas da Fase 1 respondidas via query/count (sem o arquivo no contexto)
  tools_edit   tarefas de edição via insert/update/delete
  file_json    tarefas de edição com o JSON no contexto + edit_file(old_str, new_str)
  file_yaml    idem, com YAML
  mcp_read     como tools_read, mas contra o servidor MCP real do agentrec (--backend mcp)
  mcp_edit     como tools_edit, contra o servidor MCP real (--backend mcp)
A leitura com o arquivo no contexto é a da Fase 1 (reaproveitada no relatório).

Uso: uv run python -m bench.run_phase2 [--limit N]
"""

import argparse
import json
import re
import threading
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor

import yaml

from .datasets import DATASETS, SIZES, generate
from .edits import make_edits, same_state
from .formats import FORMATS
from .questions import is_correct, make_questions
from .run_phase1 import MODELS, OUT, PRICES, SYSTEM as READ_SYSTEM, load_key
from .store import READ_TOOLS, WRITE_TOOLS, Store, handle

RAW = OUT / "phase2_raw.jsonl"
SIZE = "M"
MAX_TURNS = 25

EDIT_FILE_TOOL = [{"type": "function", "function": {
    "name": "edit_file",
    "description": "Substitui old_str por new_str no arquivo. old_str deve aparecer exatamente uma vez.",
    "parameters": {"type": "object", "properties": {
        "old_str": {"type": "string"}, "new_str": {"type": "string"}}, "required": ["old_str", "new_str"]}}}]


def agent(client, model, messages, tools, on_tool):
    st = {"in_tokens": 0, "cached_tokens": 0, "out_tokens": 0, "turns": 0, "tool_calls": 0, "tool_errors": 0}
    for _ in range(MAX_TURNS):
        resp = client.chat.completions.create(model=model, temperature=0, max_tokens=4000,
                                              messages=messages, tools=tools)
        u = resp.usage
        st["in_tokens"] += u.prompt_tokens
        st["out_tokens"] += u.completion_tokens
        st["cached_tokens"] += getattr(getattr(u, "prompt_tokens_details", None), "cached_tokens", 0) or 0
        st["turns"] += 1
        msg = resp.choices[0].message
        if not msg.tool_calls:
            return msg.content or "", st
        messages.append({"role": "assistant", "content": msg.content, "tool_calls": [
            {"id": tc.id, "type": "function",
             "function": {"name": tc.function.name, "arguments": tc.function.arguments}}
            for tc in msg.tool_calls]})
        for tc in msg.tool_calls:
            st["tool_calls"] += 1
            try:
                out = on_tool(tc.function.name, json.loads(tc.function.arguments or "{}"))
            except Exception as e:
                st["tool_errors"] += 1
                out = f"erro: {e}"
            messages.append({"role": "tool", "tool_call_id": tc.id, "content": str(out)})
    return None, st


def parse_answer(txt):
    m = re.search(r"\{.*\}", txt or "", re.S)
    if m:
        try:
            return json.loads(m.group(0)).get("resposta")
        except (json.JSONDecodeError, AttributeError):
            pass
    return txt


def tools_system(store: Store, extra: str) -> str:
    return (f"Você acessa uma base de dados apenas por ferramentas; o arquivo não está no contexto. "
            f"Esquema:\n{store.describe()}\n\n{extra}")


def build_jobs(limit, backend="proto"):
    read_mode = "mcp_read" if backend == "mcp" else "tools_read"
    edit_modes = ("mcp_edit",) if backend == "mcp" else ("tools_edit", "file_json", "file_yaml")
    jobs = []
    for name in DATASETS:
        tipo, recs = generate(name, SIZES[SIZE])
        for m in MODELS:
            for q in make_questions(name, recs)[:limit]:
                jobs.append(dict(mode=read_mode, model=m, dataset=name, id=q["id"], kind=q["kind"],
                                 question=q["question"], expected=q["answer"]))
            for t in make_edits(name, recs)[:limit]:
                for mode in edit_modes:
                    jobs.append(dict(mode=mode, model=m, dataset=name, id=t["id"], kind=t["kind"],
                                     task=t["task"], expected=t["expected"]))
    return jobs


def run_job(client, j):
    if j["mode"].startswith("mcp_"):
        from . import mcp_backend
        return mcp_backend.run_job(client, j, READ_SYSTEM, parse_answer, MAX_TURNS)
    tipo, recs = generate(j["dataset"], SIZES[SIZE])
    row = {k: v for k, v in j.items() if k != "expected"}
    if j["mode"] == "tools_read":
        store = Store(tipo, recs)
        msgs = [{"role": "system", "content": tools_system(store, READ_SYSTEM)},
                {"role": "user", "content": j["question"]}]
        txt, st = agent(client, j["model"], msgs, READ_TOOLS, lambda n, a: handle(store, n, a))
        got = parse_answer(txt)
        row.update(got=got, correct=is_correct(j["expected"], got), **st)
    elif j["mode"] == "tools_edit":
        store = Store(tipo, recs)
        msgs = [{"role": "system", "content": tools_system(
                    store, "Aplique a alteração pedida usando as ferramentas e responda 'pronto' ao terminar.")},
                {"role": "user", "content": j["task"]}]
        _, st = agent(client, j["model"], msgs, WRITE_TOOLS, lambda n, a: handle(store, n, a))
        row.update(correct=same_state(j["expected"], store.recs), valid=True, **st)
    else:
        fmt = j["mode"].split("_")[1]
        doc = {"text": FORMATS[fmt](tipo, recs)}

        def edit_file(name, a):
            n = doc["text"].count(a["old_str"])
            if n != 1:
                raise ValueError(f"old_str encontrado {n} vezes; precisa ser exatamente 1")
            doc["text"] = doc["text"].replace(a["old_str"], a["new_str"])
            return "ok"

        msgs = [{"role": "system", "content": "Você edita arquivos com a ferramenta edit_file. "
                 "Aplique a alteração pedida e responda 'pronto' ao terminar."},
                {"role": "user", "content": f"Arquivo dados.{fmt}:\n```\n{doc['text']}\n```\n\nTarefa: {j['task']}"}]
        _, st = agent(client, j["model"], msgs, EDIT_FILE_TOOL, edit_file)
        try:
            data = json.loads(doc["text"]) if fmt == "json" else yaml.safe_load(doc["text"])
            got, valid = data[tipo], True
        except Exception:
            got, valid = [], False
        row.update(correct=valid and same_state(j["expected"], got), valid=valid, **st)
    return row


def run(jobs, workers):
    from openai import OpenAI
    client = OpenAI()
    done = set()
    if RAW.exists():
        done = {(d["mode"], d["model"], d["id"]) for d in map(json.loads, RAW.read_text().splitlines())}
    todo = [j for j in jobs if (j["mode"], j["model"], j["id"]) not in done]
    print(f"{len(todo)} sessões pendentes ({len(jobs) - len(todo)} já feitas)")
    lock = threading.Lock()

    def go(j):
        try:
            row = run_job(client, j)
        except Exception as e:
            print(f"erro {j['mode']} {j['model']} {j['id']}: {e}")
            return
        with lock, RAW.open("a") as f:
            f.write(json.dumps(row, ensure_ascii=False, default=str) + "\n")

    with ThreadPoolExecutor(workers) as ex:
        list(ex.map(go, todo))


def cost(d):
    pin, pc, pout = PRICES[d["model"]]
    return ((d["in_tokens"] - d["cached_tokens"]) * pin + d["cached_tokens"] * pc + d["out_tokens"] * pout) / 1e6


DIRETAS = {"lookup", "lista", "relacao", "texto"}


def report() -> str:
    p2 = [json.loads(l) for l in RAW.read_text().splitlines()]
    p1 = [json.loads(l) for l in (OUT / "phase1_raw.jsonl").read_text().splitlines()]
    gab = {q["id"]: q["answer"] for n in DATASETS for q in make_questions(n, generate(n, SIZES[SIZE])[1])}
    reads = defaultdict(list)
    for d in p1:
        if d["size"] == SIZE and d["format"] in ("json", "recview"):
            d["correct"] = is_correct(gab[d["qid"]], d["got"])
            d["turns"] = 1
            reads[(d["model"], f"contexto ({d['format']})")].append(d)
    for d in p2:
        if d["mode"] in ("tools_read", "mcp_read"):
            label = "ferramentas (protótipo)" if d["mode"] == "tools_read" else "agentrec MCP"
            reads[(d["model"], label)].append(d)

    pct = lambda xs: f"{sum(x['correct'] for x in xs) / len(xs):.0%}" if xs else "—"
    avg = lambda xs, k: sum(x[k] for x in xs) / len(xs) if xs else 0
    out = ["# Fase 2 — ferramentas vs. arquivo no contexto (tamanho M, 50 registros)", "",
           "## Leitura", "",
           "| modelo | modo | geral | leitura direta | agregação | tokens de entrada/pergunta | US$/1000 perguntas |",
           "|---|---|---:|---:|---:|---:|---:|"]
    for (m, mode), xs in sorted(reads.items()):
        dire = [x for x in xs if x["kind"] in DIRETAS]
        agg = [x for x in xs if x["kind"] not in DIRETAS]
        out.append(f"| {m} | {mode} | **{pct(xs)}** | {pct(dire)} | {pct(agg)} | "
                   f"{avg(xs, 'in_tokens'):.0f} | {1000 * sum(cost(x) for x in xs) / len(xs):.2f} |")

    kinds = ["alterar", "lista", "inserir", "remover", "massa"]
    out += ["", "## Edição", "",
            "| modelo | modo | geral | " + " | ".join(kinds) +
            " | arquivo inválido | erros de ferramenta | turnos | tokens de entrada/tarefa | US$/1000 tarefas |",
            "|---|---|---:|" + "---:|" * len(kinds) + "---:|---:|---:|---:|---:|"]
    edits = defaultdict(list)
    for d in p2:
        if d["mode"] not in ("tools_read", "mcp_read"):
            edits[(d["model"], d["mode"])].append(d)
    for (m, mode), xs in sorted(edits.items()):
        out.append(f"| {m} | {mode} | **{pct(xs)}** | " +
                   " | ".join(pct([x for x in xs if x["kind"] == k]) for k in kinds) +
                   f" | {sum(not x['valid'] for x in xs)} | {sum(x['tool_errors'] for x in xs)} | "
                   f"{avg(xs, 'turns'):.1f} | {avg(xs, 'in_tokens'):.0f} | "
                   f"{1000 * sum(cost(x) for x in xs) / len(xs):.2f} |")
    total = sum(cost(d) for d in p2)
    out += ["", f"Sessões da Fase 2: {len(p2)} · custo real aproximado: US$ {total:.2f}", ""]
    return "\n".join(out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--limit", type=int)
    ap.add_argument("--workers", type=int, default=8)
    ap.add_argument("--backend", choices=["proto", "mcp"], default="proto",
                    help="proto = protótipo Python (Fase 2 original); mcp = servidor MCP do agentrec (CA-20)")
    a = ap.parse_args()
    load_key()
    if a.backend == "mcp":
        from . import mcp_backend
        mcp_backend.build()
    run(build_jobs(a.limit, a.backend), a.workers)
    text = report()
    (OUT / "phase2.md").write_text(text, encoding="utf-8")
    print(text)


if __name__ == "__main__":
    main()
