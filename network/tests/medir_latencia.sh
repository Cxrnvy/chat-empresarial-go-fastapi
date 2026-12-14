#!/usr/bin/env bash
# Mide latencia y pérdida con 100 pings y guarda la salida con fecha y hora, para el informe.
# Uso: bash network/tests/medir_latencia.sh DESTINO ETIQUETA
#   ejemplo: bash network/tests/medir_latencia.sh 10.10.20.2 sedeB_vlan10_a_servidor
set -u
DEST="${1:?falta la IP de destino}"; ETQ="${2:?falta una etiqueta para el archivo}"
OUT="$(dirname "$0")/latencia_${ETQ}_$(date +%Y%m%d_%H%M%S).txt"
{
  echo "# Medición de latencia"
  echo "fecha: $(date '+%Y-%m-%d %H:%M:%S %z')"
  echo "origen: $(hostname)   destino: $DEST"
  ping -c 100 "$DEST"
} | tee "$OUT"
echo; echo "Guardado en $OUT"
