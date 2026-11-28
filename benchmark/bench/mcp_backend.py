"""Backend do benchmark que fala com o servidor MCP real do agentrec (CA-20, D-14).

Usa as ferramentas e descrições que o próprio servidor publica. Cada sessão
trabalha numa cópia do dataset, exportado como recfile com %key e %type.
"""

import asyncio
import json
import subprocess
import tempfile
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

from .datasets import SIZES, generate
from .edits import same_state
from .formats import columns, flatten, to_rec
from .questions import is_correct

ROOT = Path(__file__).resolve().parent.parent
BIN = ROOT / ".bin" / "agentrec"
READ_TOOLS = ("query", "count")
EDIT_TOOLS = ("query", "count", "insert", "update", "delete")
LISTS = ("Tags", "Depende", "Sinonimos")
PROVENANCE = ("Created_by", "Created_at", "Updated_by", "Updated_at")


def build() -> None:
    subprocess.run(["go", "build", "-o", str(BIN), "./cmd/agentrec"], cwd=ROOT.parent, check=True)


def typed_rec(tipo: str, recs: list[dict]) -> str:
    """O mesmo `rec` da Fase 0, com %type para números e booleanos."""
    flat = [flatten(r) for r in recs]
    cols = columns(flat)

    def all_of(c, pred):
        vals = [r[c] for r in flat if c in r]
        return bool(vals) and all(pred(v) for v in vals)

    ints = [c for c in cols if all_of(c, lambda v: isinstance(v, int) and not isinstance(v, bool))]
    reals = [c for c in cols if c not in ints and all_of(c, lambda v: isinstance(v, (int, float)) and not isinstance(v, bool))]
    bools = [c for c in cols if all_of(c, lambda v: isinstance(v, bool))]
    head = [f"%rec: {tipo}", "%key: Id"]
    for fields, kind in ((ints, "int"), (reals, "real"), (bools, "bool")):
        if fields:
            head.append(f"%type: {','.join(fields)} {kind}")
    body = to_rec(tipo, recs).split("\n", 3)[3]
    return "\n".join(head) + "\n\n" + body


def read_state(path: Path) -> list[dict]:
    out = subprocess.run([str(BIN), "query", str(path), "--format", "json", "--limit", "100000",
                          "--include-expired", "--include-superseded"], capture_output=True, text=True, check=True)
    recs = []
    for r in json.loads(out.stdout)["records"]:
        rec: dict = {}
        for k, v in r.items():
            if k in PROVENANCE:
                continue
            if k in LISTS and not isinstance(v, list):
                v = [v]
            if k.startswith("Opcoes_"):
                rec.setdefault("Opcoes", {})[k[len("Opcoes_"):]] = v
            else:
                rec[k] = v
        recs.append(rec)
    return recs


def _openai_tools(tools, allowed):
    return [{"type": "function", "function": {"name": t.name, "description": t.description,
                                              "parameters": t.input_schema}}
            for t in tools if t.name in allowed]


async def _agent(client, model, messages, tools, session, max_turns):
    st = {"in_tokens": 0, "cached_tokens": 0, "out_tokens": 0, "turns": 0, "tool_calls": 0, "tool_errors": 0}
    for _ in range(max_turns):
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
            {"id": tc.id, "type": "function", "function": {"name": tc.function.name, "arguments": tc.function.arguments}}
            for tc in msg.tool_calls]})
        for tc in msg.tool_calls:
            st["tool_calls"] += 1
            try:
                args = json.loads(tc.function.arguments or "{}")
                res = await session.call_tool(tc.function.name, args)
                text = "".join(getattr(c, "text", "") for c in res.content)
                if res.is_error:
                    st["tool_errors"] += 1
            except Exception as e:  # argumento JSON inválido etc.
                st["tool_errors"] += 1
                text = f"error: {e}"
            messages.append({"role": "tool", "tool_call_id": tc.id, "content": text})
    return None, st


async def _run(client, j, read_system, parse_answer, max_turns):
    tipo, recs = generate(j["dataset"], SIZES["M"])
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / f"{j['dataset']}.rec"
        path.write_text(typed_rec(tipo, recs), encoding="utf-8")
        params = StdioServerParameters(command=str(BIN), args=["mcp", str(path)])
        async with stdio_client(params) as (r, w):
            async with ClientSession(r, w) as session:
                await session.initialize()
                tools = (await session.list_tools()).tools
                describe = "".join(c.text for c in (await session.call_tool("describe", {})).content)
                base = ("Você acessa uma base de dados apenas por ferramentas; o arquivo não está no contexto. "
                        f"Esquema:\n{describe}\n\n")
                row = {k: v for k, v in j.items() if k != "expected"}
                if j["mode"] == "mcp_read":
                    msgs = [{"role": "system", "content": base + read_system},
                            {"role": "user", "content": j["question"]}]
                    txt, st = await _agent(client, j["model"], msgs, _openai_tools(tools, READ_TOOLS), session, max_turns)
                    got = parse_answer(txt)
                    row.update(got=got, correct=is_correct(j["expected"], got), **st)
                else:
                    msgs = [{"role": "system", "content": base +
                             "Aplique a alteração pedida usando as ferramentas e responda 'pronto' ao terminar."},
                            {"role": "user", "content": j["task"]}]
                    _, st = await _agent(client, j["model"], msgs, _openai_tools(tools, EDIT_TOOLS), session, max_turns)
                    row.update(correct=same_state(j["expected"], read_state(path)), valid=True, **st)
                return row


def run_job(client, j, read_system, parse_answer, max_turns=25):
    return asyncio.run(_run(client, j, read_system, parse_answer, max_turns))
