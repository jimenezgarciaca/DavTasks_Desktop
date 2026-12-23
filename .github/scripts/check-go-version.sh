#!/usr/bin/env bash
# Avisa en el resumen del CI si hay una versión de corrección de Go más nueva
# que la de la línea toolchain de go.mod. No falla: es un recordatorio.
set -euo pipefail
actual=$(sed -n 's/^toolchain go//p' go.mod)
if [ -z "$actual" ]; then
  echo "::warning title=Versión de Go::go.mod no tiene línea toolchain"
  exit 0
fi
rama=${actual%.*}
json=$(curl -fsSL --max-time 20 'https://go.dev/dl/?mode=json') || {
  echo "::warning title=Versión de Go::no se pudo consultar go.dev"
  exit 0
}
ultima=$(printf '%s' "$json" | python3 -c '
import json, sys
rama = sys.argv[1]
vs = [r["version"][2:] for r in json.load(sys.stdin) if r.get("stable") and r["version"].startswith("go" + rama + ".")]
print(max(vs, key=lambda v: [int(x) for x in v.split(".")]) if vs else "")
' "$rama")
if [ -n "$ultima" ] && [ "$ultima" != "$actual" ]; then
  echo "::warning title=Versión de Go::hay Go $ultima; go.mod usa $actual. Subir la línea toolchain."
else
  echo "Go $actual es la última de la rama $rama."
fi
