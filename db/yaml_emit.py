"""YAML-emitter i samma stil som data/sundsvall-it-people.yaml.

Behövs för att skriva in nya personer utan att tappa kommentarerna i
filhuvudet (PyYAML:s safe_dump kan inte bevara dem).

Stilen:
    - id: x
      name: "Nisse"
      competence: [a, b]
      contact: { email: "a@b.se" }
      sources:
        - { url: ..., type: ... }
"""

from __future__ import annotations

from typing import Any

import yaml


def _scalar(value: Any) -> str:
    """En skalär som YAML-scalar (flow-stil), korrekt citerad.

    Dumpas inuti en flow-mapp så att tecken som '?', '#' och ':' citeras.
    """
    dumped = yaml.safe_dump(
        {"v": value}, default_flow_style=True, allow_unicode=True, width=10**6
    ).strip()
    if not (dumped.startswith("{v: ") and dumped.endswith("}")):
        raise ValueError(f"okänt scalar-format: {dumped!r}")
    return dumped[4:-1].strip()


def _is_scalar_list(value: Any) -> bool:
    return isinstance(value, list) and all(not isinstance(v, (dict, list)) for v in value)


def _flow_map(mapping: dict) -> str:
    parts = [f"{_scalar(str(key))}: {_scalar(value)}" for key, value in mapping.items()]
    return "{ " + ", ".join(parts) + " }"


def emit_entry(entry: dict) -> list[str]:
    """En personpost som YAML-rader (nyckelnivå 4 mellanslag, utan '- ')."""
    pad = "    "
    inner = "      "
    lines: list[str] = []
    for key, value in entry.items():
        if value is None:
            lines.append(f"{pad}{key}:")
        elif isinstance(value, dict):
            lines.append(f"{pad}{key}: " + ("{}" if not value else _flow_map(value)))
        elif isinstance(value, list):
            if not value:
                lines.append(f"{pad}{key}: []")
            elif _is_scalar_list(value):
                items = ", ".join(_scalar(v) for v in value)
                lines.append(f"{pad}{key}: [{items}]")
            else:
                lines.append(f"{pad}{key}:")
                for item in value:
                    if isinstance(item, dict):
                        lines.append(f"{inner}- {_flow_map(item)}")
                    else:
                        lines.append(f"{inner}- {_scalar(item)}")
        else:
            lines.append(f"{pad}{key}: {_scalar(value)}")
    return lines


def emit_people(people: list[dict]) -> str:
    out: list[str] = []
    for entry in people:
        lines = emit_entry(entry)
        out.append("  - " + lines[0][4:])
        out.extend(lines[1:])
    return "\n".join(out)
