#!/usr/bin/env python3
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""Write vendor.yaml again with overrides.extraFields filled from the spec.

  updatefields.py <vendor.yaml> <out.yaml>

A kind made by a POST takes its spec fields from that call's body, which
leaves out what only the update takes (a project's merge trains, a group's
allowed IP ranges). vendor.yaml's `updateFields` lists the item paths to
complete: each field the item's PUT takes, its POST does not and its GET
answers is added. The controller sends it with the update that follows the
create, once the read shows it differs.

Left out:
- a field the GET does not answer: it would differ on every read;
- a file upload, which a JSON body cannot carry;
- a field the generator counts as a secret output;
- the item's `skip` list, each with its reason in vendor.yaml.
"""
import os
import sys

import yaml

# The runtime's generator, for its rule on secret outputs (RUNTIME, as
# hack/gen/generate.sh finds it).
sys.path.insert(0, os.path.join(os.environ.get("RUNTIME") or os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "krm-rest-runtime"), "gen"))
import krmgen  # noqa: E402

LOADER = getattr(yaml, "CSafeLoader", yaml.SafeLoader)
PROSE = ("description", "summary", "title", "example", "examples")


def secret(name):
    n = name.lower().replace("_", "").replace("-", "")
    return n.endswith(krmgen.SECRET_ENDS) and not n.startswith(("masked", "redacted", "hashed"))


def deref(doc, node):
    while isinstance(node, dict) and "$ref" in node:
        ref = node["$ref"]
        node = doc
        for part in ref.removeprefix("#/").split("/"):
            node = node[part.replace("~1", "/").replace("~0", "~")]
    return node


def facts(doc, s):
    """A schema with its references filled in and without the vendor's words. A property may be named description."""
    s = deref(doc, s)
    if isinstance(s, list):
        return [facts(doc, x) for x in s]
    if not isinstance(s, dict):
        return s
    out = {}
    for k, v in s.items():
        if k == "properties":
            out[k] = {name: facts(doc, p) for name, p in v.items()}
        elif k not in PROSE:
            out[k] = facts(doc, v)
    return out


def fields(doc, holder):
    """The top-level fields of a request body or response, whatever its content type."""
    out = {}
    for media in (deref(doc, holder).get("content") or {}).values():
        out.update(deref(doc, media["schema"]).get("properties") or {})
    return out


def upload(schema):
    return schema.get("format") == "binary" or schema.get("type") == "file"


def main():
    src, dst = sys.argv[1], sys.argv[2]
    with open(src) as f:
        cfg = yaml.load(f, LOADER)
    paths = {}
    for spec in cfg["specs"]:
        with open(os.path.join(os.path.dirname(os.path.abspath(src)), spec["file"])) as f:
            doc = yaml.load(f, LOADER)
        for path, ops in doc["paths"].items():
            paths.setdefault(path.removeprefix(spec.get("strip", "")), (doc, ops))
    extra = cfg["overrides"].setdefault("extraFields", {})
    for item, opts in (cfg.pop("updateFields", None) or {}).items():
        skip = (opts or {}).get("skip") or []
        doc, ops = paths[item]
        coll_doc, coll = paths[item.rsplit("/", 1)[0]]
        create = fields(coll_doc, coll["post"]["requestBody"])
        update = fields(doc, ops["put"]["requestBody"])
        read = fields(doc, ops["get"]["responses"]["200"])
        found = {n: s for n, s in update.items() if n in read and n not in create}
        if unused := sorted(set(skip) - set(found)):
            sys.exit(f"updateFields: {item} would not add {', '.join(unused)}: drop it from skip")
        add = {n: facts(doc, s) for n, s in found.items() if n not in skip and not secret(n) and not upload(deref(doc, s))}
        if not add:
            sys.exit(f"updateFields: {item} adds nothing")
        target = extra.setdefault(item, {})
        for name, schema in add.items():
            target.setdefault(name, schema)
    with open(dst, "w") as f:
        yaml.safe_dump(cfg, f, sort_keys=False, width=1000)


if __name__ == "__main__":
    main()
