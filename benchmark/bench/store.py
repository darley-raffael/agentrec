"""Protótipo do motor de consulta/edição exposto ao agente como ferramentas (H3).

Não é o produto: só o mínimo para testar se acessar dados por ferramentas
é mais preciso e mais barato do que colocar o arquivo no contexto.
"""

import copy
import json
import re

from .formats import to_recview

OPS = ["eq", "ne", "contains", "word", "missing", "present", "gt", "lt"]


def _kind(v) -> str:
    if isinstance(v, bool):
        return "booleano"
    if isinstance(v, int):
        return "inteiro"
    if isinstance(v, float):
        return "decimal"
    if isinstance(v, list):
        return "lista"
    return "texto"


class Store:
    def __init__(self, tipo: str, recs: list[dict]):
        self.tipo = tipo
        self.recs = copy.deepcopy(recs)
        self.schema = self._infer()

    # ---------- esquema ----------

    def _infer(self) -> dict:
        """caminho -> {kind, count, values} (como um %type/%allowed inferido)."""
        sch: dict[tuple, dict] = {}
        for r in self.recs:
            for path, v in self._walk(r):
                s = sch.setdefault(path, {"kind": _kind(v), "count": 0, "values": set()})
                s["count"] += 1
                for x in (v if isinstance(v, list) else [v]):
                    s["values"].add(json.dumps(x, ensure_ascii=False) if not isinstance(x, str) else x)
        return sch

    @staticmethod
    def _walk(rec, prefix=()):
        for k, v in rec.items():
            if isinstance(v, dict):
                yield from Store._walk(v, prefix + (k,))
            else:
                yield prefix + (k,), v

    def describe(self) -> str:
        n = len(self.recs)
        lines = [f"Tipo {self.tipo}: {n} registros. Chave: Id. Campos:"]
        for path, s in self.schema.items():
            req = "obrigatório" if s["count"] == n else f"opcional, presente em {s['count']}"
            vals = ""
            if s["kind"] != "decimal" and 1 < len(s["values"]) <= 8:
                vals = "; valores: " + ", ".join(sorted(s["values"]))
            lines.append(f"- {'.'.join(path)} ({s['kind']}, {req}{vals})")
        return "\n".join(lines)

    def _path(self, field: str) -> tuple:
        if "." in field:
            p = tuple(field.split("."))
        elif "_" in field and (field.split("_", 1)[0],) not in self.schema:
            p = tuple(field.split("_", 1))
        else:
            p = (field,)
        if p not in self.schema and p != ("Id",):
            raise ValueError(f"campo desconhecido: {field}. Campos: "
                             + ", ".join(".".join(x) for x in self.schema))
        return p

    def _coerce(self, path: tuple, value):
        kind = self.schema[path]["kind"]
        if kind == "lista":
            return [str(x) for x in value] if isinstance(value, list) else [str(value)]
        if kind == "booleano":
            return value if isinstance(value, bool) else str(value).strip().lower() in ("true", "sim", "1")
        if kind == "inteiro":
            return int(value)
        if kind == "decimal":
            return float(value)
        return str(value)

    # ---------- leitura ----------

    @staticmethod
    def _get(rec, path):
        cur = rec
        for p in path:
            if not isinstance(cur, dict) or p not in cur:
                return None
            cur = cur[p]
        return cur

    def _match(self, rec, where) -> bool:
        for c in where or []:
            path, op = self._path(c["field"]), c["op"]
            v = self._get(rec, path)
            if op == "missing":
                ok = v is None
            elif op == "present":
                ok = v is not None
            elif v is None:
                ok = op == "ne"
            else:
                want = c.get("value")
                if op in ("eq", "ne"):
                    eq = v == self._coerce(path, want) if not isinstance(v, list) else str(want) in v
                    ok = eq if op == "eq" else not eq
                elif op == "contains":
                    ok = str(want) in v if isinstance(v, list) else str(want).casefold() in str(v).casefold()
                elif op == "word":
                    ok = bool(re.search(rf"\b{re.escape(str(want))}\b", " ".join(map(str, v)) if isinstance(v, list) else str(v), re.I))
                elif op in ("gt", "lt"):
                    ok = (v > self._coerce(path, want)) if op == "gt" else (v < self._coerce(path, want))
                else:
                    raise ValueError(f"operador inválido: {op}. Use: {', '.join(OPS)}")
            if not ok:
                return False
        return True

    def query(self, where=None, fields=None, limit=50) -> str:
        hits = [r for r in self.recs if self._match(r, where)]
        shown = hits[:limit]
        if fields:
            paths = [self._path(f) for f in fields]
            shown = [{".".join(p): self._get(r, p) for p in paths if self._get(r, p) is not None} for r in shown]
        extra = f" (mostrando {len(shown)})" if len(hits) > len(shown) else ""
        return f"{len(hits)} registros{extra}\n" + (to_recview(self.tipo, shown) if shown else "")

    def count(self, where=None) -> str:
        return str(sum(1 for r in self.recs if self._match(r, where)))

    # ---------- escrita (com validação) ----------

    def _nest(self, fields: dict) -> dict:
        rec: dict = {}
        for k, v in fields.items():
            if isinstance(v, dict):
                for k2, v2 in v.items():
                    p = self._path(f"{k}.{k2}")
                    rec.setdefault(k, {})[k2] = self._coerce(p, v2)
            else:
                p = self._path(k)
                if len(p) == 2:
                    rec.setdefault(p[0], {})[p[1]] = self._coerce(p, v)
                else:
                    rec[k] = self._coerce(p, v) if p != ("Id",) else str(v)
        return rec

    def insert(self, record: dict) -> str:
        rec = self._nest(record)
        if "Id" not in rec:
            raise ValueError("o campo Id é obrigatório")
        if any(r["Id"] == rec["Id"] for r in self.recs):
            raise ValueError(f"Id {rec['Id']} já existe")
        faltando = [".".join(p) for p, s in self.schema.items()
                    if s["count"] == len(self.recs) and self._get(rec, p) is None]
        if faltando:
            raise ValueError("campos obrigatórios ausentes: " + ", ".join(faltando))
        self.recs.append(rec)
        return f"inserido {rec['Id']}"

    def update(self, where, set=None, append=None) -> str:
        if not where:
            raise ValueError("where é obrigatório em update")
        dup = {*(set or {})} & {*(append or {})}  # "set" é o parâmetro, não o builtin
        if dup:
            raise ValueError(f"use set OU append no mesmo campo ({', '.join(dup)}); "
                             "append já cria a lista se o campo não existir")
        n = 0
        for r in self.recs:
            if not self._match(r, where):
                continue
            for k, v in (set or {}).items():
                p = self._path(k)
                tgt = r if len(p) == 1 else r.setdefault(p[0], {})
                tgt[p[-1]] = self._coerce(p, v)
            for k, v in (append or {}).items():
                p = self._path(k)
                r.setdefault(p[0], []).extend(self._coerce(p, v))
            n += 1
        return f"{n} registros alterados"

    def delete(self, where) -> str:
        if not where:
            raise ValueError("where é obrigatório em delete")
        antes = len(self.recs)
        self.recs = [r for r in self.recs if not self._match(r, where)]
        return f"{antes - len(self.recs)} registros removidos"


# ---------- definição das ferramentas para a API ----------

_WHERE = {
    "type": "array",
    "description": "condições combinadas com E. Campos aninhados: Pai.filho. "
                   "eq/ne em lista testam se contém o item; contains = substring; word = palavra inteira.",
    "items": {"type": "object", "properties": {
        "field": {"type": "string"},
        "op": {"type": "string", "enum": OPS},
        "value": {"type": ["string", "number", "boolean"]}},
        "required": ["field", "op"]},
}


def _tool(name, desc, props, req):
    return {"type": "function", "function": {"name": name, "description": desc, "parameters": {
        "type": "object", "properties": props, "required": req}}}


READ_TOOLS = [
    _tool("query", "Lista registros que satisfazem as condições, em tabela compacta "
          "(primeira linha Tipo[n]{campos|...}; campo vazio = ausente; listas separadas por ';').",
          {"where": _WHERE, "fields": {"type": "array", "items": {"type": "string"},
                                       "description": "campos a retornar (todos se omitido)"},
           "limit": {"type": "integer"}}, []),
    _tool("count", "Conta registros que satisfazem as condições.", {"where": _WHERE}, []),
]
WRITE_TOOLS = READ_TOOLS + [
    _tool("insert", "Insere um registro. Listas como arrays; objetos aninhados como objetos.",
          {"record": {"type": "object"}}, ["record"]),
    _tool("update", "Altera registros que satisfazem where. set substitui valores; append acrescenta itens a listas (cria o campo se não existir). Não use set e append no mesmo campo.",
          {"where": _WHERE, "set": {"type": "object"}, "append": {"type": "object"}}, ["where"]),
    _tool("delete", "Remove registros que satisfazem where.", {"where": _WHERE}, ["where"]),
]


def handle(store: Store, name: str, args: dict) -> str:
    fn = {"query": store.query, "count": store.count, "insert": store.insert,
          "update": store.update, "delete": store.delete}[name]
    return fn(**args)
