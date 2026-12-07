#!/usr/bin/env bash
# Demostración de extremo a extremo de la entrega final: levanta el servicio FastAPI real, el servidor
# Go (HTTP + TCP) y dos clientes, y comprueba autenticación, operaciones, errores y recursos protegidos.
# Todas las contraseñas de este script son valores de demostración y viven solo en esta ejecución.
# Uso, desde la carpeta app-go:   bash scripts/demo_final.sh
set -u
cd "$(dirname "$0")/.."
ROOT="$(cd .. && pwd)"
WORK="$(mktemp -d)"
# DEMO_HOST permite repetir la prueba con la IP de red de la máquina (por ejemplo DEMO_HOST=192.168.1.20) en vez de 127.0.0.1.
HOST="${DEMO_HOST:-127.0.0.1}"
FAST="http://$HOST:18000"; API="http://$HOST:18080"; PUSH="$HOST:19090"
PW_CESAR="Azul-Montana-Lluvia-2026"; PW_ARIEL="Verde-Rio-Piedra-2026"; PW_JORGE="Rojo-Cielo-Arena-2026"
PASS=0; FAIL=0
cleanup() { kill ${FAST_PID:-} ${GO_PID:-} ${C1_PID:-} 2>/dev/null; wait 2>/dev/null; rm -rf "$WORK"; }
trap cleanup EXIT

say()  { printf '\n=== %s\n' "$*"; }
# check "descripción" esperado obtenido
check() { if [ "$2" = "$3" ]; then PASS=$((PASS+1)); printf '  OK   %s (HTTP %s)\n' "$1" "$3"; else FAIL=$((FAIL+1)); printf '  FALLA %s (esperado %s, obtenido %s)\n' "$1" "$2" "$3"; fi; }
# http METHOD RUTA [TOKEN] [JSON] -> deja el código en $CODE y el cuerpo en $BODY
http() {
  local m="$1" p="$2" t="${3:-}" d="${4:-}"
  local args=(-s -o "$WORK/body" -w '%{http_code}' -X "$m" "$API$p")
  [ -n "$t" ] && args+=(-H "Authorization: Bearer $t")
  [ -n "$d" ] && args+=(-H 'Content-Type: application/json' -d "$d")
  CODE="$(curl "${args[@]}")"; BODY="$(cat "$WORK/body")"
}
token_from_body() { python3 -c 'import json,sys;print(json.loads(sys.argv[1])["token"])' "$BODY"; }

say "0. Compilando el servidor y el cliente Go"
mkdir -p bin && go build -o bin/server ./cmd/server && go build -o bin/client ./cmd/client || exit 1

say "1. Levantando el servicio de autenticación FastAPI (base de datos temporal)"
export AUTH_DB_PATH="$WORK/auth.db" AUTH_LOG_PATH="$WORK/security.log"
export AUTH_SECRET_KEY="$(python3 -c 'import secrets; print(secrets.token_urlsafe(48))')"
( cd "$ROOT/auth-service" && AUTH_ADMIN_PASSWORD="$PW_CESAR" python3 -m app.cli create-admin --username cesar )
( cd "$ROOT/auth-service" && exec python3 -m uvicorn app.server:app --host "$HOST" --port 18000 --log-level warning ) & FAST_PID=$!
for _ in $(seq 1 40); do curl -s "$FAST/docs" >/dev/null && break; sleep 0.25; done
CESAR_TOKEN="$(curl -s -X POST "$FAST/auth/login" -H 'Content-Type: application/json' -d "{\"username\":\"cesar\",\"password\":\"$PW_CESAR\"}" | python3 -c 'import json,sys;print(json.load(sys.stdin)["access_token"])')"
[ -n "$CESAR_TOKEN" ] || { echo "No se pudo iniciar sesión como cesar en FastAPI"; exit 1; }
for u in ariel:"$PW_ARIEL" jorge:"$PW_JORGE"; do
  curl -s -o /dev/null -X POST "$FAST/admin/users" -H "Authorization: Bearer $CESAR_TOKEN" -H 'Content-Type: application/json' -d "{\"username\":\"${u%%:*}\",\"password\":\"${u#*:}\",\"role\":\"user\"}"
done
curl -s -o /dev/null -X POST "$FAST/auth/logout" -H "Authorization: Bearer $CESAR_TOKEN"
echo "  Usuarios creados en FastAPI: cesar (admin), ariel, jorge"

say "2. Levantando el servidor de chat Go (HTTP en $API, TCP en $PUSH)"
cp data/users.json data/rooms.json "$WORK"/
./bin/server -http "${API#http://}" -push "$PUSH" -auth-url "$FAST" -data "$WORK" > "$WORK/server.log" 2>&1 & GO_PID=$!
for _ in $(seq 1 40); do curl -s "$API/health" >/dev/null && break; sleep 0.25; done
http GET /health; check "el servidor responde en /health" 200 "$CODE"

say "3. Autenticación (integración con FastAPI)"
http POST /login "" '{"username":"ariel","password":"incorrecta"}';           check "login con contraseña incorrecta se rechaza" 401 "$CODE"
http POST /login "" '{"username":"fantasma","password":"loquesea-12345"}';    check "login con usuario inexistente se rechaza" 401 "$CODE"
http POST /login "" '{"username":"ariel"}';                                   check "login sin contraseña se rechaza" 400 "$CODE"
http POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}";    check "login con credenciales válidas" 200 "$CODE"; ARIEL="$(token_from_body)"
http POST /login "" "{\"username\":\"jorge\",\"password\":\"$PW_JORGE\"}";    check "login de jorge" 200 "$CODE"; JORGE="$(token_from_body)"
http POST /login "" "{\"username\":\"cesar\",\"password\":\"$PW_CESAR\"}";    check "login de cesar (administrador)" 200 "$CODE"; CESAR="$(token_from_body)"
http GET /rooms;                                                              check "recurso protegido sin token se rechaza" 401 "$CODE"
http GET /rooms "token-inventado";                                            check "recurso protegido con token falso se rechaza" 401 "$CODE"
http GET /rooms "$ARIEL";                                                     check "recurso protegido con token válido" 200 "$CODE"
echo "  Respuesta de /rooms: $BODY"

say "4. Operaciones: registrar, consultar, modificar y eliminar mensajes"
http POST /rooms/general/messages "$ARIEL" '{"text":"hola equipo"}';          check "enviar mensaje a una sala (POST)" 201 "$CODE"
http POST /rooms/general/messages "$ARIEL" '{"text":"   "}';                  check "mensaje vacío se rechaza" 400 "$CODE"
http POST /rooms/inexistente/messages "$ARIEL" '{"text":"x"}';                check "sala inexistente (recurso no encontrado)" 404 "$CODE"
http POST /rooms/proyectos/messages "$JORGE" '{"text":"x"}';                  check "enviar a una sala sin ser miembro (no autorizado)" 403 "$CODE"
http POST /rooms/general/messages "$ARIEL" '{texto mal formado';              check "JSON mal formado se rechaza" 400 "$CODE"
http POST /direct/jorge/messages "$ARIEL" '{"text":"mensaje privado"}';       check "enviar mensaje directo" 201 "$CODE"
http GET "/rooms/general/messages?limit=5" "$JORGE";                          check "consultar historial de la sala (GET)" 200 "$CODE"
echo "  Historial: $BODY"
http PUT /messages/1 "$JORGE" '{"text":"intento de cambio"}';                 check "editar un mensaje ajeno se rechaza" 403 "$CODE"
http PUT /messages/1 "$ARIEL" '{"text":"hola equipo (corregido)"}';           check "editar un mensaje propio (PUT)" 200 "$CODE"
http PUT /messages/999 "$ARIEL" '{"text":"x"}';                               check "editar un mensaje inexistente" 404 "$CODE"
http DELETE /messages/1 "$JORGE";                                             check "borrar un mensaje ajeno siendo usuario se rechaza" 403 "$CODE"
http DELETE /messages/1 "$CESAR";                                             check "el administrador borra un mensaje ajeno (DELETE)" 204 "$CODE"
http DELETE /messages/1 "$CESAR";                                             check "borrar un mensaje ya borrado" 404 "$CODE"
http PATCH /rooms "$ARIEL";                                                   check "método HTTP no permitido" 405 "$CODE"

say "5. Mensajes en tiempo real por TCP entre dos clientes independientes"
{ sleep 4; echo "/quit"; } | CHAT_PASSWORD="$PW_JORGE" ./bin/client -server "$API" -push "$PUSH" -user jorge > "$WORK/jorge.out" 2>&1 & C1_PID=$!
sleep 1.5
{ echo "/say general hola jorge, ¿ves esto en vivo?"; sleep 1; echo "/edit 3 hola jorge, ¿ves esto en vivo? (corregido)"; sleep 1; echo "/delete 3"; sleep 0.5; echo "/quit"; } | CHAT_PASSWORD="$PW_ARIEL" ./bin/client -server "$API" -push "$PUSH" -user ariel > "$WORK/ariel.out" 2>&1
wait $C1_PID 2>/dev/null
echo "--- salida del cliente de ariel ---";  cat "$WORK/ariel.out"
echo "--- salida del cliente de jorge (recibió en tiempo real) ---"; cat "$WORK/jorge.out"
grep -q "ves esto en vivo" "$WORK/jorge.out" && { PASS=$((PASS+1)); echo "  OK   jorge recibió el mensaje en tiempo real"; } || { FAIL=$((FAIL+1)); echo "  FALLA jorge no recibió el mensaje"; }
grep -q "\[editado\]" "$WORK/jorge.out" && { PASS=$((PASS+1)); echo "  OK   jorge recibió la edición"; } || { FAIL=$((FAIL+1)); echo "  FALLA sin evento de edición"; }
grep -q "\[borrado\]" "$WORK/jorge.out" && { PASS=$((PASS+1)); echo "  OK   jorge recibió el borrado"; } || { FAIL=$((FAIL+1)); echo "  FALLA sin evento de borrado"; }

say "6. Cierre de sesión"
http POST /logout "$ARIEL";                                                   check "logout" 200 "$CODE"
http GET /rooms "$ARIEL";                                                     check "el token revocado ya no sirve" 401 "$CODE"

say "7. Servicio de autenticación no disponible (se apaga FastAPI)"
kill $FAST_PID; wait $FAST_PID 2>/dev/null; FAST_PID=""; sleep 0.5
http POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}";    check "login con FastAPI caído da error controlado" 503 "$CODE"; echo "  Mensaje: $BODY"
http GET /rooms "$JORGE";                                                     check "recurso protegido con FastAPI caído da error controlado" 503 "$CODE"
http GET /health;                                                             check "el servidor de chat sigue vivo" 200 "$CODE"
echo "--- cliente de consola con FastAPI caído ---"
printf '/rooms\n' | CHAT_PASSWORD="$PW_ARIEL" ./bin/client -server "$API" -push "$PUSH" -user ariel

say "8. Revisión del registro del servidor (no debe contener contraseñas, tokens ni texto de mensajes)"
if grep -E "$PW_ARIEL|$PW_JORGE|$PW_CESAR|$ARIEL|$JORGE|$CESAR|hola equipo|mensaje privado|ves esto" "$WORK/server.log" >/dev/null; then FAIL=$((FAIL+1)); echo "  FALLA hay datos sensibles en el registro"; else PASS=$((PASS+1)); echo "  OK   el registro no contiene datos sensibles"; fi
echo "--- primeras líneas del registro ---"; head -8 "$WORK/server.log"
ls -l "$WORK/messages.jsonl" | awk '{print "  permisos de messages.jsonl:", $1}'

say "Resumen: $PASS comprobaciones correctas, $FAIL con falla"
[ "$FAIL" -eq 0 ]
