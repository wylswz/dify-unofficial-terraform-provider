#!/usr/bin/env python3
"""Normalize Dify's OpenAPI 3.1.0 schema to OpenAPI 3.0.3 for oapi-codegen.

Reads the canonical upstream schema (api/openapi.json) and writes a 3.0.3
compatible copy without mutating the upstream file:
  - openapi: "3.1.0" -> "3.0.3"
  - anyOf: [T, {"type": "null"}] -> T with nullable: true
  - const: X -> enum: [X]
  - examples: [X, ...] -> example: X
  - strips standalone {"type": "null"} schemas where needed
"""

from __future__ import annotations

import copy
import json
import sys
from typing import Any


def _is_null_schema(schema: Any) -> bool:
    if not isinstance(schema, dict):
        return False
    if schema.get("type") == "null":
        return True
    # Already-normalized child from recursive pass: {"nullable": True} with no type/$ref.
    return schema.get("nullable") is True and "type" not in schema and "$ref" not in schema and "allOf" not in schema


def _normalize_schema(node: Any) -> Any:
    if isinstance(node, list):
        return [_normalize_schema(item) for item in node]
    if not isinstance(node, dict):
        return node

    out: dict[str, Any] = {}
    for k, v in node.items():
        if k == "examples" and isinstance(v, list):
            if v and "example" not in node:
                out["example"] = v[0]
            continue
        if k == "const":
            out["enum"] = [v]
            continue
        out[k] = _normalize_schema(v)

    # Convert 3.1 `type: ["string", "null"]` -> `type: "string", nullable: true`.
    t = out.get("type")
    if isinstance(t, list):
        non_null = [x for x in t if x != "null"]
        has_null = "null" in t
        if len(non_null) == 1:
            out["type"] = non_null[0]
            if has_null:
                out["nullable"] = True
        elif not non_null:
            out.pop("type", None)
            out["nullable"] = True

    # Convert Pydantic v2 `anyOf: [T, {"type": "null"}]` -> T + nullable: true.
    for comb in ("anyOf", "oneOf"):
        variants = out.get(comb)
        if not isinstance(variants, list):
            continue
        non_null = [v for v in variants if not _is_null_schema(v)]
        has_null = len(non_null) < len(variants)
        if not has_null:
            continue

        if len(non_null) == 1:
            sole = copy.deepcopy(non_null[0])
            out.pop(comb, None)
            if isinstance(sole, dict) and "$ref" in sole and len(sole) == 1:
                # OpenAPI 3.0 does not allow sibling keywords next to $ref;
                # wrap in allOf + nullable so oapi-codegen emits a pointer type.
                out["allOf"] = [sole]
                out["nullable"] = True
            elif isinstance(sole, dict):
                # Merge the unwrapped schema while preserving parent metadata
                # (description, default, title, etc.).
                for sk, sv in sole.items():
                    out.setdefault(sk, sv)
                out["nullable"] = True
        else:
            out[comb] = non_null
            out["nullable"] = True

    if out.get("type") == "null":
        out.pop("type", None)
        out["nullable"] = True

    # Ensure optional (non-required) object properties serialize with omitempty
    # so nil pointers are omitted instead of sending explicit JSON nulls to
    # Pydantic PATCH endpoints that use model_dump(exclude_unset=True).
    # Exception: LoadBalancingEntryPayload.credential_id uses explicit JSON null
    # to represent the inherit-active-credential entry.
    props = out.get("properties")
    if isinstance(props, dict):
        required = set(out.get("required") or [])
        title = out.get("title")
        for prop_name, prop_schema in props.items():
            if prop_name not in required and isinstance(prop_schema, dict):
                if title == "LoadBalancingEntryPayload" and prop_name == "credential_id":
                    prop_schema["x-omitempty"] = False
                else:
                    prop_schema.setdefault("x-omitempty", True)

    return out


def normalize_document(doc: dict[str, Any]) -> dict[str, Any]:
    normalized = _normalize_schema(doc)
    normalized["openapi"] = "3.0.3"
    return normalized


def main() -> int:
    if len(sys.argv) != 3:
        print(f"usage: {sys.argv[0]} <input-openapi-3.1.json> <output-openapi-3.0.json>", file=sys.stderr)
        return 1

    with open(sys.argv[1], encoding="utf-8") as f:
        doc = json.load(f)

    out = normalize_document(doc)

    with open(sys.argv[2], "w", encoding="utf-8") as f:
        json.dump(out, f, indent=2, sort_keys=True)
        f.write("\n")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
