#!/usr/bin/env bash
# Validación final de seguridad (Fase 4 de Fundamentos de Seguridad).
# Levanta el servicio FastAPI real y el servidor de chat en Go real, y ejecuta las pruebas PS-xx del plan
# de la Fase 2 más las que surgieron al integrar Go con FastAPI. Cada prueba imprime lo que se hizo, lo que
# respondió el sistema y un estado: APROBADA, PARCIAL o FALLIDA. Las pruebas que revelan una carencia real
# (por ejemplo, tráfico sin cifrar) salen FALLIDAS a propósito: el resultado esperado es el del requisito.
# Todas las contraseñas de este script son valores de demostración que solo viven durante la ejecución.
#
# Uso, desde la raíz del repositorio y con el entorno virtual de auth-service activado:
#   bash docs/fase4-seguridad/validacion_fase4.sh
# La captura de tráfico (PS-10) necesita root; si no lo tiene, esa parte queda como NO EJECUTADA y se indica
# cómo hacerla (sudo python3 docs/fase4-seguridad/captura_trafico.py ...).
set -u
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
APP="$ROOT/app-go"; AUTH="$ROOT/auth-service"
WORK="$(mktemp -d)"
HOST=127.0.0.1
FAST="http://$HOST:18000"; API="http://$HOST:18080"; PUSH="$HOST:19090"; TLSP=18443
PW_CESAR="Azul-Montana-Lluvia-2026"; PW_ARIEL="Verde-Rio-Piedra-2026"; PW_JORGE="Rojo-Cielo-Arena-2026"
PW_LUCIA="Naranja-Bosque-Nube-2026"; PW_BLOQ="Gris-Volcan-Mar-2026"; PW_AB="Misma-Clave-Compartida-2026"
RESUMEN=()
T_OK=0; T_BAD=0
cleanup() { kill ${FAST_PID:-} ${GO_PID:-} ${TLS_PID:-} ${SNIF_PID:-} ${C1_PID:-} 2>/dev/null; wait 2>/dev/null; rm -rf "$WORK"; }
trap cleanup EXIT

inicio() { T_OK=0; T_BAD=0; T_ID="$1"; T_NOM="$2"; printf '\n=== %s  %s\n' "$1" "$2"; }
fin() {
  local est; if [ $T_BAD -eq 0 ] && [ $T_OK -gt 0 ]; then est=APROBADA; elif [ $T_OK -eq 0 ]; then est=FALLIDA; else est=PARCIAL; fi
  if [ "$T_ID" = "PS-10" ] && [ "${SNIFF_OK:-1}" -eq 0 ] && [ "$est" = APROBADA ]; then est="PARCIAL(sin captura)"; fi
  printf '  >> RESULTADO %s: %s (%s comprobaciones correctas, %s con falla)\n' "$T_ID" "$est" "$T_OK" "$T_BAD"
  RESUMEN+=("$T_ID|$est|$T_NOM|$T_OK|$T_BAD")
}
ok()   { T_OK=$((T_OK+1));  printf '  OK     %s\n' "$1"; }
mal()  { T_BAD=$((T_BAD+1)); printf '  FALLA  %s\n' "$1"; }
check()     { if [ "$2" = "$3" ]; then ok "$1 (HTTP $3)"; else mal "$1 (esperado $2, obtenido $3)"; fi; }
check_any() { case " $2 " in *" $3 "*) ok "$1 (HTTP $3)";; *) mal "$1 (esperado uno de: $2, obtenido $3)";; esac; }
cond()      { if eval "$2"; then ok "$1"; else mal "$1"; fi; }
mask() { sed -E 's/"(token|access_token)": ?"[^"]{12}[^"]*"/"\1":"<enmascarado>"/g' | cut -c1-230; }
# call BASE METODO RUTA [TOKEN] [JSON]  -> deja $CODE y $BODY
call() {
  local b="$1" m="$2" p="$3" t="${4:-}" d="${5:-}"
  local a=(-s -o "$WORK/body" -w '%{http_code}' -X "$m" "$b$p")
  [ -n "$t" ] && a+=(-H "Authorization: Bearer $t")
  [ -n "$d" ] && a+=(-H 'Content-Type: application/json' -d "$d")
  CODE="$(curl "${a[@]}")"; BODY="$(cat "$WORK/body")"
}
show() { printf '    %s %s -> HTTP %s %s\n' "$1" "$2" "$CODE" "$(printf '%s' "$BODY" | mask)"; }
go_()  { call "$API" "$@"; }    # servidor de chat
fa_()  { call "$FAST" "$@"; }   # servicio de autenticación
tok()  { python3 -c 'import json,sys;print(json.loads(sys.argv[1])["token"])' "$BODY"; }

echo "Validación de seguridad, Fase 4. Directorio temporal: $WORK"
echo "Fecha: $(date -u +%Y-%m-%dT%H:%M:%SZ)   Go: $(go version | awk '{print $3}')   Python: $(python3 -V)"

# ------------------------------------------------------------------ preparación
export AUTH_DB_PATH="$WORK/auth.db" AUTH_LOG_PATH="$WORK/security.log"
export AUTH_SECRET_KEY="$(python3 -c 'import secrets; print(secrets.token_urlsafe(48))')"
mkdir -p "$APP/bin" && ( cd "$APP" && go build -o bin/server ./cmd/server && go build -o bin/client ./cmd/client ) || exit 1
( cd "$AUTH" && AUTH_ADMIN_PASSWORD="$PW_CESAR" python3 -m app.cli create-admin --username cesar )
( cd "$AUTH" && exec python3 -m uvicorn app.server:app --host $HOST --port 18000 --log-level warning ) & FAST_PID=$!
for _ in $(seq 1 40); do curl -s "$FAST/docs" >/dev/null && break; sleep 0.25; done
fa_ POST /auth/login "" "{\"username\":\"cesar\",\"password\":\"$PW_CESAR\"}"
CESAR_FA="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["access_token"])' "$BODY")"
for u in ariel:"$PW_ARIEL" jorge:"$PW_JORGE" lucia:"$PW_LUCIA" bloqueo:"$PW_BLOQ" prueba_a:"$PW_AB" prueba_b:"$PW_AB"; do
  fa_ POST /admin/users "$CESAR_FA" "{\"username\":\"${u%%:*}\",\"password\":\"${u#*:}\",\"role\":\"user\"}"
done
fa_ POST /auth/logout "$CESAR_FA"
cp "$APP/data/rooms.json" "$WORK/"
python3 - "$APP/data/users.json" "$WORK/users.json" <<'PY'
import json, sys
u = json.load(open(sys.argv[1])); u.append({"username": "bloqueo", "role": "user", "active": True})
json.dump(u, open(sys.argv[2], "w"))
PY
( cd "$APP" && exec ./bin/server -http "${API#http://}" -push "$PUSH" -auth-url "$FAST" -data "$WORK" > "$WORK/server.log" 2>&1 ) & GO_PID=$!
for _ in $(seq 1 40); do curl -s "$API/health" >/dev/null && break; sleep 0.25; done
echo "Cuentas de prueba creadas en FastAPI: cesar (administrador), ariel, jorge, lucia, bloqueo, prueba_a, prueba_b"
echo "Directorio del chat (users.json): cesar admin, ariel, jorge, lucia desactivada, bloqueo"

# ------------------------------------------------------------------ PS-01
inicio PS-01 "Inicio de sesión con credenciales válidas"
go_ POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}"; show POST /login
check "login válido de un usuario" 200 "$CODE"; ARIEL="$(tok)"
cond "la respuesta trae un token y el rol user" "printf '%s' '$BODY' | grep -q '\"role\":\"user\"' && [ -n '$ARIEL' ]"
go_ POST /login "" "{\"username\":\"jorge\",\"password\":\"$PW_JORGE\"}"; check "login de otro usuario" 200 "$CODE"; JORGE="$(tok)"
go_ POST /login "" "{\"username\":\"cesar\",\"password\":\"$PW_CESAR\"}"; show POST /login; check "login del administrador" 200 "$CODE"; CESAR="$(tok)"
cond "la respuesta del administrador trae rol admin" "printf '%s' '$BODY' | grep -q '\"role\":\"admin\"'"
go_ GET /rooms "$ARIEL"; show GET /rooms; check "el token recién emitido abre un recurso protegido" 200 "$CODE"
fin

# ------------------------------------------------------------------ PS-02
inicio PS-02 "Inicio de sesión con credenciales inválidas"
go_ POST /login "" "{\"username\":\"ariel\",\"password\":\"incorrecta-123456\"}"; show POST /login; check "contraseña incorrecta se rechaza" 401 "$CODE"; B1="$BODY"
go_ POST /login "" "{\"username\":\"fantasma\",\"password\":\"incorrecta-123456\"}"; show POST /login; check "usuario inexistente se rechaza" 401 "$CODE"; B2="$BODY"
cond "ambos rechazos devuelven exactamente el mismo mensaje" "[ '$B1' = '$B2' ]"
cond "el rechazo no entrega ningún token" "! printf '%s' '$B1' | grep -q token"
go_ POST /login "" '{"username":"ariel"}'; show POST /login; check "login sin contraseña se rechaza" 400 "$CODE"
fin

# ------------------------------------------------------------------ PS-03
inicio PS-03 "Bloqueo de la cuenta tras 5 intentos fallidos"
for i in 1 2 3 4 5; do go_ POST /login "" "{\"username\":\"bloqueo\",\"password\":\"mala-clave-$i-xxxx\"}"; printf '    intento fallido %s -> HTTP %s\n' "$i" "$CODE"; done
go_ POST /login "" "{\"username\":\"bloqueo\",\"password\":\"$PW_BLOQ\"}"; show POST /login "(contraseña correcta, cuenta bloqueada)"
check "con la cuenta bloqueada se rechaza incluso la contraseña correcta" 401 "$CODE"
cond "el rechazo por bloqueo es igual al de una contraseña errónea (no revela el bloqueo)" "[ '$BODY' = '$B1' ]"
cond "el bloqueo quedó en el registro de FastAPI (account_locked, 900 s)" "grep -q '\"event\": \"account_locked\".*\"lock_seconds\": 900' '$WORK/security.log'"
go_ POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}"; check "el bloqueo de una cuenta no afecta a las demás" 200 "$CODE"
fin

# ------------------------------------------------------------------ PS-04
inicio PS-04 "Recurso protegido sin sesión válida (sin token, alterado y falsificado)"
go_ GET /rooms; show GET /rooms "(sin token)"; check "sin token" 401 "$CODE"
go_ GET /rooms "esto.no.es-un-token"; show GET /rooms "(token inventado)"; check "token inventado" 401 "$CODE"
ALT="${ARIEL%?}X"; go_ GET /rooms "$ALT"; show GET /rooms "(token alterado en el último carácter)"; check "token alterado" 401 "$CODE"
FALSO="$(python3 - <<'PY'
import base64, hashlib, hmac, json, time
b = lambda d: base64.urlsafe_b64encode(json.dumps(d, separators=(",", ":")).encode()).rstrip(b"=")
h, c = b({"alg": "HS256", "typ": "JWT"}), b({"sub": "cesar", "role": "admin", "sid": "inventada", "iat": int(time.time()), "exp": int(time.time()) + 3600})
f = h + b"." + c
print((f + b"." + base64.urlsafe_b64encode(hmac.new(b"otra-clave-que-no-es-la-del-servicio", f, hashlib.sha256).digest()).rstrip(b"=")).decode())
PY
)"
go_ GET /rooms "$FALSO"; show GET /rooms "(token de administrador firmado con otra clave)"; check "token falsificado con rol admin" 401 "$CODE"
go_ DELETE /messages/1 "$FALSO"; check "el token falsificado tampoco permite borrar mensajes" 401 "$CODE"
fin

# ------------------------------------------------------------------ PS-05
inicio PS-05 "Acceso permitido a recursos autorizados"
go_ POST /rooms/general/messages "$ARIEL" '{"text":"mensaje de validación 1"}'; show POST /rooms/general/messages; check "un miembro envía a su sala" 201 "$CODE"
go_ GET "/rooms/general/messages?limit=5" "$JORGE"; show GET "/rooms/general/messages"; check "otro miembro lee el historial de la misma sala" 200 "$CODE"
go_ POST /direct/jorge/messages "$ARIEL" '{"text":"mensaje directo de validación"}'; check "envío de mensaje directo" 201 "$CODE"
go_ GET /direct/ariel/messages "$JORGE"; check "el destinatario lee el mensaje directo" 200 "$CODE"
go_ GET /who "$ARIEL"; check "ver usuarios conectados" 200 "$CODE"
fa_ GET /admin/users "$CESAR"; show GET /admin/users "(administrador)"; check "el administrador lista usuarios en FastAPI" 200 "$CODE"
go_ PUT /messages/1 "$ARIEL" '{"text":"mensaje de validación 1 (corregido)"}'; check "el autor edita su propio mensaje" 200 "$CODE"
fin

# ------------------------------------------------------------------ PS-06
inicio PS-06 "Operaciones sin permiso: usuario común frente a funciones de administrador"
fa_ POST /admin/users "$ARIEL" "{\"username\":\"intruso\",\"password\":\"Clave-Larga-Segura-2026\",\"role\":\"admin\"}"; show POST /admin/users "(usuario común)"; check "crear cuentas, siendo usuario común" 403 "$CODE"
fa_ GET /admin/stats "$ARIEL"; show GET /admin/stats "(usuario común)"; check "ver estadísticas, siendo usuario común" 403 "$CODE"
fa_ GET /admin/sessions "$ARIEL"; check "ver sesiones activas, siendo usuario común" 403 "$CODE"
fa_ GET /admin/stats "$CESAR"; show GET /admin/stats "(administrador)"; check "el administrador sí puede ver estadísticas" 200 "$CODE"
go_ PUT /messages/1 "$JORGE" '{"text":"intento de cambio ajeno"}'; show PUT /messages/1 "(otro usuario)"; check "editar un mensaje ajeno" 403 "$CODE"
go_ DELETE /messages/1 "$JORGE"; show DELETE /messages/1 "(otro usuario)"; check "borrar un mensaje ajeno siendo usuario común" 403 "$CODE"
go_ DELETE /messages/1 "$CESAR"; show DELETE /messages/1 "(administrador)"; check "el administrador sí borra un mensaje ajeno" 204 "$CODE"
cond "el borrado ajeno denegado quedó en el registro del servidor de chat (usuario, origen, 403)" "grep -q 'evento=\"DELETE /messages/1\" usuario=\"jorge\".*rechazado.*403' '$WORK/server.log'"
cond "el intento del usuario común quedó en el registro de FastAPI (access_denied)" "grep -q '\"event\": \"access_denied\".*\"user\": \"ariel\"' '$WORK/security.log'"
fin

# ------------------------------------------------------------------ PS-07
inicio PS-07 "Acceso a una sala de la que no se es miembro"
go_ GET "/rooms/proyectos/messages?limit=5" "$JORGE"; show GET /rooms/proyectos/messages "(jorge no es miembro)"; check "leer el historial de una sala ajena" 403 "$CODE"
go_ POST /rooms/proyectos/messages "$JORGE" '{"text":"no debería poder"}'; check "escribir en una sala ajena" 403 "$CODE"
cond "el acceso denegado a la sala quedó en el registro del servidor de chat (usuario, origen, 403)" "grep -q 'evento=\"GET /rooms/proyectos/messages\" usuario=\"jorge\".*rechazado.*403' '$WORK/server.log'"
go_ GET "/direct/cesar/messages" "$JORGE"; check "los mensajes directos son solo del par de personas (jorge consulta los suyos con cesar)" 200 "$CODE"
cond "esa consulta no incluye mensajes de otras conversaciones" "! printf '%s' '$BODY' | grep -q 'mensaje directo de validación'"
go_ GET "/rooms/proyectos/messages?limit=5" "$ARIEL"; check "un miembro de esa sala sí puede leerla" 200 "$CODE"
fin

# ------------------------------------------------------------------ PS-15
inicio PS-15 "Solicitudes con información incorrecta o incompleta"
go_ POST /rooms/general/messages "$ARIEL" '{"text":"   "}'; show POST /rooms/general/messages "(texto vacío)"; check "mensaje vacío" 400 "$CODE"
LARGO="$(python3 -c 'print("a"*1001)')"; go_ POST /rooms/general/messages "$ARIEL" "{\"text\":\"$LARGO\"}"; check "mensaje de 1001 caracteres" 400 "$CODE"
go_ POST /rooms/general/messages "$ARIEL" '{texto mal formado'; show POST /rooms/general/messages "(JSON mal formado)"; check "JSON mal formado" 400 "$CODE"
go_ POST /rooms/general/messages "$ARIEL" '{"text":"hola","admin":true}'; check "campo desconocido en el cuerpo" 400 "$CODE"
ENORME="$(python3 -c 'print("b"*20000)')"; go_ POST /rooms/general/messages "$ARIEL" "{\"text\":\"$ENORME\"}"; check_any "cuerpo de 20 KB (supera el límite)" "400 413" "$CODE"
go_ PUT /messages/abc "$ARIEL" '{"text":"x"}'; check "identificador no numérico" 400 "$CODE"
go_ PUT /messages/99999 "$ARIEL" '{"text":"x"}'; check "mensaje inexistente" 404 "$CODE"
go_ POST /rooms/no-existe/messages "$ARIEL" '{"text":"x"}'; check "sala inexistente" 404 "$CODE"
go_ POST "/direct/ariel/messages" "$ARIEL" '{"text":"a mí mismo"}'; check "mensaje directo a uno mismo" 400 "$CODE"
go_ PATCH /rooms "$ARIEL"; check "método HTTP no permitido" 405 "$CODE"
fa_ POST /admin/users "$CESAR" "{\"username\":\"debil\",\"password\":\"corta123\",\"role\":\"user\"}"; show POST /admin/users "(contraseña de 8 caracteres)"; check "FastAPI rechaza una contraseña corta" 422 "$CODE"
fa_ POST /admin/users "$CESAR" "{\"username\":\"debil\",\"password\":\"qwertyuiop12\",\"role\":\"user\"}"; show POST /admin/users "(contraseña larga pero de la lista de comunes)"; check "FastAPI rechaza una contraseña común" 422 "$CODE"
fin

# ------------------------------------------------------------------ PS-08 y PS-19
inicio PS-08 "Cierre de sesión: el token cerrado deja de servir"
go_ POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}"; A2="$(tok)"
go_ GET /rooms "$A2"; check "antes de cerrar sesión el token sirve" 200 "$CODE"
go_ POST /logout "$A2"; show POST /logout; check "cierre de sesión" 200 "$CODE"
go_ GET /rooms "$A2"; show GET /rooms "(token ya cerrado)"; check "el token cerrado se rechaza en el servidor de chat" 401 "$CODE"
fa_ GET /auth/validate "$A2"; check "FastAPI también lo rechaza" 401 "$CODE"
fin

inicio PS-19 "Revocación de una sesión viva por el administrador"
go_ POST /login "" "{\"username\":\"jorge\",\"password\":\"$PW_JORGE\"}"; J2="$(tok)"
go_ GET /rooms "$J2"; check "la sesión de jorge está viva" 200 "$CODE"
fa_ GET /admin/sessions "$CESAR"
SID="$(python3 -c 'import json,sys;print(" ".join(s["session_id"] for s in json.loads(sys.argv[1]) if s["username"]=="jorge"))' "$BODY")"
for s in $SID; do fa_ POST "/admin/sessions/$s/revoke" "$CESAR"; done
printf '    sesiones de jorge revocadas por el administrador: %s\n' "$(echo $SID | wc -w)"
go_ GET /rooms "$J2"; show GET /rooms "(sesión revocada)"; check "el servidor de chat rechaza la sesión revocada de inmediato" 401 "$CODE"
go_ GET /rooms "$JORGE"; check "los tokens anteriores de la misma cuenta también quedaron revocados" 401 "$CODE"
go_ POST /login "" "{\"username\":\"jorge\",\"password\":\"$PW_JORGE\"}"; check "la cuenta no está bloqueada: puede abrir una sesión nueva" 200 "$CODE"; JORGE="$(tok)"
fin

# ------------------------------------------------------------------ PS-18
inicio PS-18 "Cuenta desactivada"
go_ POST /login "" "{\"username\":\"lucia\",\"password\":\"$PW_LUCIA\"}"; show POST /login "(lucia: válida en FastAPI, desactivada en el chat)"
check_any "cuenta desactivada en el directorio del chat no entra" "401 403" "$CODE"
go_ POST /login "" "{\"username\":\"prueba_a\",\"password\":\"$PW_AB\"}"; show POST /login "(prueba_a: válida en FastAPI, ausente del directorio del chat)"; check_any "una cuenta que existe en FastAPI pero no en el directorio del chat no entra" "401 403 404" "$CODE"
fa_ POST /admin/users/ariel/active "$CESAR" '{"active":false}'; show POST /admin/users/ariel/active "(el administrador desactiva a ariel)"; check "el administrador desactiva la cuenta" 200 "$CODE"
go_ GET /rooms "$ARIEL"; check_any "su token deja de servir en el servidor de chat" "401 403" "$CODE"
go_ POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}"; check "ya no puede iniciar sesión" 401 "$CODE"
fa_ POST /admin/users/ariel/active "$CESAR" '{"active":true}'
fin

# ------------------------------------------------------------------ PS-20
inicio PS-20 "El endpoint de validación solo responde al servidor de chat"
fa_ GET /auth/validate "$ARIEL"; fa_ POST /auth/login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}"; AF="$(python3 -c 'import json,sys;print(json.loads(sys.argv[1])["access_token"])' "$BODY")"
fa_ GET /auth/validate "$AF"; show GET /auth/validate "(consulta directa a FastAPI, sin pasar por el servidor de chat)"
check "diseño de la Fase 2: un cliente que no es el servidor de chat debería ser rechazado" 403 "$CODE"
fa_ GET /auth/validate; check "sin token se rechaza" 401 "$CODE"
fin

# ------------------------------------------------------------------ PS-09
inicio PS-09 "Protección de las contraseñas almacenadas"
python3 - "$WORK/auth.db" <<'PY'
import sqlite3, sys
for u, h in sqlite3.connect(sys.argv[1]).execute("SELECT username, password_hash FROM users ORDER BY username"):
    print(f"    {u:<10} {h[:44]}...")
PY
cat > "$WORK/chk_hash.py" <<'PY'
import sqlite3, sys
d = dict(sqlite3.connect(sys.argv[1]).execute("SELECT username, password_hash FROM users"))
if sys.argv[2] == "prefijo":
    sys.exit(0 if d and all(h.startswith("$argon2id$") for h in d.values()) else 1)
sys.exit(0 if d["prueba_a"] != d["prueba_b"] else 1)
PY
cond "todas las filas empiezan con \$argon2id\$ (ninguna contraseña legible)" "python3 '$WORK/chk_hash.py' '$WORK/auth.db' prefijo"
cond "prueba_a y prueba_b comparten contraseña pero tienen hashes distintos (sal única)" "python3 '$WORK/chk_hash.py' '$WORK/auth.db' distintos"
ENC=0; for p in "$PW_ARIEL" "$PW_JORGE" "$PW_CESAR" "$PW_AB"; do grep -aq -- "$p" "$WORK/auth.db" "$WORK/security.log" "$WORK/server.log" && ENC=$((ENC+1)); done
cond "ninguna de las 4 contraseñas de demostración aparece en la base ni en los registros (se buscó en los bytes de los archivos)" "[ $ENC -eq 0 ]"
ls -l "$WORK/auth.db" "$WORK/security.log" | awk '{print "    permisos:", $1, $NF}' | sed "s#$WORK/##"
fin

# ------------------------------------------------------------------ PS-14
inicio PS-14 "Cifrado en reposo del historial de mensajes"
echo "    primera línea de messages.jsonl:"; head -c 200 "$WORK/messages.jsonl" | head -1 | sed 's/^/      /'
cond "el texto de los mensajes NO se puede leer en el archivo sin la clave (requisito RF-SEC-08)" "! grep -aq 'directo de validación' '$WORK/messages.jsonl'"
printf '    permisos de messages.jsonl: %s (medida complementaria, no cifra el contenido)\n' "$(stat -c %a "$WORK/messages.jsonl")"
fin

# ------------------------------------------------------------------ PS-10
inicio PS-10 "Protección de las comunicaciones"
SNIFF_OK=1
python3 "$ROOT/docs/fase4-seguridad/captura_trafico.py" "$WORK/cap" "18080,19090,18443,18000" > "$WORK/sniff.out" 2>&1 & SNIF_PID=$!
for _ in $(seq 1 20); do grep -q 'LISTO\|SIN_PERMISOS' "$WORK/sniff.out" && break; sleep 0.2; done
if grep -q SIN_PERMISOS "$WORK/sniff.out"; then SNIFF_OK=0; echo "    La captura necesita permisos de root: esta parte quedó NO EJECUTADA."; echo "    Para hacerla: sudo python3 docs/fase4-seguridad/captura_trafico.py captura 18080,19090,18443,18000"; fi
# servicio de autenticación con TLS (certificado autofirmado de laboratorio)
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=localhost" -keyout "$WORK/k.pem" -out "$WORK/c.pem" >/dev/null 2>&1
( cd "$AUTH" && exec python3 -m uvicorn app.server:app --host $HOST --port $TLSP --ssl-keyfile "$WORK/k.pem" --ssl-certfile "$WORK/c.pem" --log-level warning ) & TLS_PID=$!
for _ in $(seq 1 40); do curl -sk "https://localhost:$TLSP/docs" >/dev/null && break; sleep 0.25; done
for v in tls1_2 tls1_3; do
  R="$(echo | openssl s_client -connect $HOST:$TLSP -$v 2>/dev/null | grep -E '^New,' | head -1)"; printf '    openssl -%s: %s\n' "$v" "$R"
  cond "FastAPI negocia $v" "echo '$R' | grep -qi 'TLSv1'"
done
cond "FastAPI no responde HTTP en claro en el puerto TLS" "[ \"\$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 http://$HOST:$TLSP/docs)\" = 000 ]"
# una sesión completa mientras se captura: login por HTTPS, login y mensajes por el chat, suscripción TCP
curl -s -o /dev/null --cacert "$WORK/c.pem" -X POST "https://localhost:$TLSP/auth/login" -H 'Content-Type: application/json' -d "{\"username\":\"cesar\",\"password\":\"$PW_CESAR\"}"
{ sleep 3; echo "/quit"; } | CHAT_PASSWORD="$PW_JORGE" "$APP/bin/client" -server "$API" -push "$PUSH" -user jorge > "$WORK/jorge.out" 2>&1 & C1_PID=$!
sleep 1.2
{ echo "/say general texto-secreto-de-prueba"; sleep 0.8; echo "/quit"; } | CHAT_PASSWORD="$PW_ARIEL" "$APP/bin/client" -server "$API" -push "$PUSH" -user ariel > "$WORK/ariel.out" 2>&1
wait $C1_PID 2>/dev/null
sleep 0.5; kill $SNIF_PID 2>/dev/null; wait $SNIF_PID 2>/dev/null; SNIF_PID=""
if [ $SNIFF_OK -eq 1 ]; then
  echo "    --- lo que ve quien captura el tráfico ---"
  for p in 18443 18080 19090 18000; do printf '    puerto %s: %s bytes capturados\n' "$p" "$(stat -c %s "$WORK/cap.$p.bin" 2>/dev/null || echo 0)"; done
  echo "    extracto del puerto 18080 (chat, HTTP):"; grep -a -E '^(POST|GET) |^Authorization|password' "$WORK/cap.18080.bin" | head -4 | sed -E 's/(Bearer )[A-Za-z0-9._-]+/\1<enmascarado>/; s/("password":")[^"]*/\1<demostración>/' | cut -c1-110 | sed 's/^/      /'
  echo "    extracto del puerto 19090 (canal TCP en vivo):"; grep -a -E 'token|texto-secreto' "$WORK/cap.19090.bin" | head -2 | sed -E 's/("token":")[^"]*/\1<enmascarado>/' | cut -c1-110 | sed 's/^/      /'
  cond "FastAPI con TLS: la captura no muestra la contraseña ni el cuerpo del login" "[ -s '$WORK/cap.18443.bin' ] && ! grep -aq 'password' '$WORK/cap.18443.bin' && ! grep -aq '$PW_CESAR' '$WORK/cap.18443.bin'"
  cond "chat HTTP: la captura NO muestra credenciales (requisito RF-SEC-06)" "! grep -aq '$PW_ARIEL' '$WORK/cap.18080.bin'"
  cond "chat HTTP: la captura NO muestra el token de sesión" "! grep -aq 'Authorization: Bearer' '$WORK/cap.18080.bin'"
  cond "canal TCP en vivo: la captura NO muestra el texto de los mensajes" "! grep -aq 'texto-secreto-de-prueba' '$WORK/cap.19090.bin'"
  cond "enlace Go a FastAPI: la captura NO muestra la contraseña" "! grep -aq '$PW_ARIEL' '$WORK/cap.18000.bin'"
fi
fin

# ------------------------------------------------------------------ PS-17
inicio PS-17 "Secretos fuera del repositorio y arranque seguro"
cond "no hay archivos .env, .db ni .log dentro del repositorio" "[ -z \"\$(find '$ROOT' -path '$ROOT/.git' -prune -o -path '*/.venv' -prune -o -path '*/bin' -prune -o \( -name '.env' -o -name '*.db' -o -name '*.log' \) -print)\" ]"
cond "no hay claves privadas ni tokens JWT escritos en los archivos" "! grep -rIlE 'BEGIN [A-Z ]*PRIVATE KEY|eyJ[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{20,}\.' '$ROOT' --exclude-dir=.git --exclude-dir=.venv --exclude-dir=bin --exclude-dir=fase4-seguridad --exclude=*.pdf --exclude=*.docx | grep -q ."
cond "AUTH_SECRET_KEY no tiene un valor escrito en el repositorio" "! grep -rIE 'AUTH_SECRET_KEY *= *[\"A-Za-z0-9_-]{24,}' '$ROOT' --exclude-dir=.git --exclude-dir=.venv --exclude-dir=bin --exclude-dir=fase4-seguridad | grep -v 'secrets.token' | grep -q ."
cond ".gitignore excluye .env, *.db y *.log" "grep -q '^\.env' '$ROOT/.gitignore' && grep -q '\.db' '$ROOT/.gitignore' && grep -q '\.log' '$ROOT/.gitignore'"
( cd "$AUTH" && env -u AUTH_SECRET_KEY python3 -c "from app.config import load_settings; load_settings()" > "$WORK/sinclave.out" 2>&1 ); RC=$?
printf '    arranque sin AUTH_SECRET_KEY: código de salida %s, mensaje: %s\n' "$RC" "$(tail -1 "$WORK/sinclave.out" | cut -c1-110)"
cond "el servicio se niega a arrancar sin el secreto de firma" "[ $RC -ne 0 ]"
fin

# ------------------------------------------------------------------ PS-16 (apaga FastAPI, por eso va casi al final)
inicio PS-16 "Servicio de autenticación no disponible"
kill $FAST_PID $TLS_PID 2>/dev/null; wait $FAST_PID $TLS_PID 2>/dev/null; FAST_PID=""; TLS_PID=""; sleep 0.5
go_ POST /login "" "{\"username\":\"ariel\",\"password\":\"$PW_ARIEL\"}"; show POST /login; check "login con FastAPI caído da un error controlado" 503 "$CODE"
go_ GET /rooms "$CESAR"; show GET /rooms "(token que era válido)"; check "un recurso protegido no se concede si no se puede validar el token" 503 "$CODE"
cond "el error no revela direcciones ni detalles internos" "! printf '%s' '$BODY' | grep -qE '127\.0\.0\.1|18000|Traceback|connection refused'"
go_ GET /health; check "el servidor de chat sigue vivo" 200 "$CODE"
fin

# ------------------------------------------------------------------ PS-13 (al final, para que el registro tenga todos los eventos)
inicio PS-13 "Registro de eventos de seguridad"
echo "    registro de FastAPI (eventos seleccionados):"
grep -E '"event": "(login_success|login_failure|account_locked|access_denied|token_rejected|session_revoke|user_active_change)"' "$WORK/security.log" | awk '!v[$0]++' | head -9 | cut -c1-170 | sed 's/^/      /'
echo "    registro del servidor de chat (login correcto, rechazos 401 y accesos denegados 403):"; { grep 'evento="login"' "$WORK/server.log" | head -2; grep '401:' "$WORK/server.log" | head -2; grep '403:' "$WORK/server.log" | head -3; } | sed -E 's/origen=127\.0\.0\.1:[0-9]+/origen=127.0.0.1/' | cut -c1-175 | sed 's/^/      /'
cond "cada línea del registro de FastAPI tiene fecha, usuario, origen y resultado" "python3 -c \"import json;[ (lambda r: all(k in r for k in ('ts','event','user','origin','result')) or (_ for _ in ()).throw(SystemExit(1)))(json.loads(l)) for l in open('$WORK/security.log')]\""
cond "el registro de FastAPI incluye revocación de sesión, desactivación de cuenta, token rechazado y acceso denegado" "grep -q '\"event\": \"session_revoke\"' '$WORK/security.log' && grep -q '\"event\": \"user_active_change\"' '$WORK/security.log' && grep -q '\"event\": \"token_rejected\"' '$WORK/security.log' && grep -q '\"event\": \"access_denied\"' '$WORK/security.log'"
cond "el registro de FastAPI tiene permisos 0600" "[ \"\$(stat -c %a '$WORK/security.log')\" = 600 ]"
cond "el registro del servidor de chat tiene líneas con usuario y resultado" "grep -qE 'usuario|user' '$WORK/server.log' && [ -s '$WORK/server.log' ]"
ENC=0; for v in "$PW_ARIEL" "$PW_JORGE" "$PW_CESAR" "$PW_BLOQ" "texto-secreto-de-prueba" "mensaje de validación" "$ARIEL" "$CESAR"; do grep -aq -- "$v" "$WORK/security.log" "$WORK/server.log" && ENC=$((ENC+1)); done
cond "ninguno de los 8 valores sensibles buscados (4 contraseñas, 2 tokens, 2 textos de mensajes) aparece en los registros" "[ $ENC -eq 0 ]"
fin

# ------------------------------------------------------------------ pruebas automáticas
echo; echo "=== Pruebas automáticas de apoyo (reloj simulado para vencimientos)"
( cd "$AUTH" && python3 -m pytest -v 2>&1 | grep -E 'PASSED|FAILED|passed|failed' | sed -E 's/ +\[ *[0-9]+%\]//' | cut -c1-120 )
( cd "$APP" && go vet ./... && go test -race ./... 2>&1 | grep -v 'no test files' )

echo; echo "=== RESUMEN"
printf '%-7s %-10s %-4s %-4s %s\n' ID ESTADO OK FALLA PRUEBA
for r in "${RESUMEN[@]}"; do IFS='|' read -r i e n o b <<<"$r"; printf '%-7s %-10s %-4s %-4s %s\n' "$i" "$e" "$o" "$b" "$n"; done
echo "PS-11  NO EJECUTADA  Escaneo de puertos y segmentación (requiere el firewall de Redes)"
echo "PS-12  NO EJECUTADA  Administración por SSH solo desde la VLAN 99 (requiere los equipos de red)"
