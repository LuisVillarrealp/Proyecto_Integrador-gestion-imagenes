#!/usr/bin/env bash
# Prueba de extremo a extremo: cliente Go -> servidor Go -> servicio FastAPI real,
# todo por HTTPS y con una CA temporal. Cubre registro, login, rechazos, roles,
# bloqueo, caída de FastAPI, estadísticas y la interfaz web (cabeceras y rutas).
#
# Requisitos: go, python3 con las dependencias de auth-services/requirements.txt, openssl.
# Uso (desde app-go/):  ./scripts/e2e-auth.sh
# No toca nada del repositorio: usa una carpeta temporal y puertos locales.
set -euo pipefail

RAIZ="$(cd "$(dirname "$0")/.." && pwd)"
AUTH_DIR="$RAIZ/../auth-services"
TMP="$(mktemp -d)"
# En Windows (Git Bash) los programas nativos como openssl, go y python no entienden
# rutas estilo /tmp/...: se convierte a formato C:/Users/.../Temp/... que todos entienden.
EXE=""
case "${OSTYPE:-}" in
  msys*|cygwin*|win32*)
    EXE=".exe"
    command -v cygpath >/dev/null 2>&1 && TMP="$(cygpath -m "$TMP")" ;;
esac
# En Windows el intérprete puede llamarse python3, python o py (y "python" a veces es un
# acceso directo de la Microsoft Store que no funciona): se usa el primero que sí corre.
PY=""
for candidato in python3 python py; do
  if command -v "$candidato" >/dev/null 2>&1 && "$candidato" -c "import sys; sys.exit(0 if sys.version_info >= (3, 10) else 1)" >/dev/null 2>&1; then
    PY="$candidato"; break
  fi
done
[ -n "$PY" ] || { echo "No se encontró Python 3.10 o superior (probé python3, python y py)"; exit 1; }
PUERTO_GO="${PUERTO_GO:-18443}"
PUERTO_AUTH="${PUERTO_AUTH:-19443}"
PIDS=()
FALLOS=0

limpiar() { for pid in "${PIDS[@]:-}"; do kill "$pid" 2>/dev/null || true; done; rm -rf "$TMP"; }
trap limpiar EXIT

ok()   { echo "  [OK]   $1"; }
mal()  { echo "  [FALLÓ] $1"; FALLOS=$((FALLOS+1)); }
# espero <descripción> <comando...>: debe salir con éxito
espero() { local d="$1"; shift; if "$@" >/dev/null 2>&1; then ok "$d"; else mal "$d"; fi; }
# rechazo <descripción> <texto esperado en el error> <comando...>: debe FALLAR y mencionar el texto
rechazo() {
  local d="$1" texto="$2"; shift 2
  local salida
  if salida="$("$@" 2>&1)"; then mal "$d (debía fallar)"; elif grep -qi -- "$texto" <<<"$salida"; then ok "$d"; else mal "$d (error inesperado: $salida)"; fi
}

echo "== Preparando certificados, binarios y servicios =="
bash "$RAIZ/scripts/gen-certs.sh" "$TMP/certs" localhost 127.0.0.1 >/dev/null
(cd "$RAIZ" && go build -o "$TMP/servidor$EXE" ./cmd/server && go build -o "$TMP/cliente$EXE" ./cmd/client)

export AUTH_DATA_DIR="$TMP/auth-data"
export AUTH_ADMIN_CONTRASENA="Admin-de-prueba-1"
export AUTH_CONFIAR_X_CLIENTE_IP=1
(cd "$AUTH_DIR" && "$PY" -m app.crear_admin --correo admin@agencia.ec --nombre "Admin Prueba" >/dev/null)

# salud <url>: éxito si el servicio responde por HTTPS confiando en la CA del proyecto.
# Se usa Python en vez de curl porque el curl de Windows puede rechazar una CA propia.
salud() {
  "$PY" - "$1" "$TMP/certs/ca.pem" <<'PY' >/dev/null 2>&1
import ssl, sys, urllib.request
contexto = ssl.create_default_context(cafile=sys.argv[2])
contexto.verify_flags &= ~ssl.VERIFY_X509_STRICT   # Python 3.13+ es más estricto con certificados propios
urllib.request.urlopen(sys.argv[1], context=contexto, timeout=3).read()
PY
}

iniciar_auth() {
  (cd "$AUTH_DIR" && exec "$PY" -m uvicorn app.main:crear_app --factory --host 127.0.0.1 --port "$PUERTO_AUTH" \
     --ssl-keyfile "$TMP/certs/servidor.key" --ssl-certfile "$TMP/certs/servidor.pem" --log-level warning) >"$TMP/auth.log" 2>&1 &
  AUTH_PID=$!; PIDS+=("$AUTH_PID")
  for _ in $(seq 1 120); do salud "https://127.0.0.1:$PUERTO_AUTH/salud" && return 0; sleep 0.5; done
  echo "FastAPI no arrancó. Registro del servicio:"; cat "$TMP/auth.log"; exit 1
}
iniciar_auth

"$TMP/servidor" -addr "127.0.0.1:$PUERTO_GO" -data "$TMP/datos" -cert "$TMP/certs/servidor.pem" -key "$TMP/certs/servidor.key" \
  -auth-url "https://127.0.0.1:$PUERTO_AUTH" -auth-ca "$TMP/certs/ca.pem" >"$TMP/servidor.log" 2>&1 &
PIDS+=($!)
SERVIDOR_OK=0
for _ in $(seq 1 60); do salud "https://127.0.0.1:$PUERTO_GO/salud" && { SERVIDOR_OK=1; break; }; sleep 0.5; done
[ "$SERVIDOR_OK" -eq 1 ] || { echo "El servidor Go no arrancó. Registro:"; cat "$TMP/servidor.log"; exit 1; }

C() { "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" -sede sede-a "$@"; }
token_de() { PI_CONTRASENA="$2" C login -correo "$1" 2>/dev/null | sed -n "s/.*PI_TOKEN=//p" || true; }

# Imagen PNG mínima válida (1x1) para las subidas.
printf 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==' | base64 -d > "$TMP/pixel.png"

echo "== 1. Sin credenciales no se entra =="
rechazo "listar sin token es rechazado" "token" env -u PI_TOKEN "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" listar
rechazo "token inventado es rechazado (401)" "401" C -token "inventado" listar

echo "== 2. Registro y activación =="
PI_CONTRASENA="Clave-de-ana-1" espero "registro de Ana" C registro -nombre "Ana" -correo ana@agencia.ec
rechazo "registro duplicado (409)" "409" env PI_CONTRASENA="Clave-de-ana-1" "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" registro -nombre "Ana" -correo ana@agencia.ec
rechazo "contraseña corta rechazada" "8 caracteres" env PI_CONTRASENA="corta" "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" registro -nombre "X Y" -correo x@agencia.ec
rechazo "cuenta pendiente no inicia sesión" "401" env PI_CONTRASENA="Clave-de-ana-1" "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" login -correo ana@agencia.ec

TOKEN_ADMIN="$(token_de admin@agencia.ec "$AUTH_ADMIN_CONTRASENA")"
[ -n "$TOKEN_ADMIN" ] && ok "login del Administrador entrega token" || mal "login del Administrador"
ID_ANA="$(C -token "$TOKEN_ADMIN" usuarios | awk '$3=="ana@agencia.ec"{print $1}')"
espero "Administrador activa a Ana y le asigna campaña" C -token "$TOKEN_ADMIN" gestionar -id "$ID_ANA" -estado activa -campanas "Camiseta 2026"

echo "== 3. Sesión, recursos protegidos y roles =="
TOKEN_ANA="$(token_de ana@agencia.ec "Clave-de-ana-1")"
[ -n "$TOKEN_ANA" ] && ok "login de Ana entrega token" || mal "login de Ana"
rechazo "login con contraseña incorrecta (401)" "401" env PI_CONTRASENA="otra-clave-mala" "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" login -correo ana@agencia.ec
espero "Ana sube una imagen a su campaña" C -token "$TOKEN_ANA" subir -archivo "$TMP/pixel.png" -nombre foto1 -campana "Camiseta 2026" -confidencialidad confidencial
rechazo "Ana NO puede subir a una campaña ajena (403)" "403" C -token "$TOKEN_ANA" subir -archivo "$TMP/pixel.png" -nombre foto2 -campana "Redes" -confidencialidad interna
rechazo "Empleado no ve la lista de usuarios (403)" "403" C -token "$TOKEN_ANA" usuarios
rechazo "Empleado no ve estadísticas (403)" "403" C -token "$TOKEN_ANA" estadisticas
rechazo "Empleado no puede darse rol de Administrador (403)" "403" C -token "$TOKEN_ANA" gestionar -id "$ID_ANA" -rol Administrador

echo "== 4. Cambios del Administrador valen de inmediato =="
espero "Administrador quita las campañas a Ana" C -token "$TOKEN_ADMIN" gestionar -id "$ID_ANA" -sin-campanas
rechazo "Ana ya no puede descargar lo de su campaña anterior (403/404)" "40[34]" C -token "$TOKEN_ANA" descargar -id "$(C -token "$TOKEN_ADMIN" listar | awk 'NR==2{print $1}')" -salida "$TMP/x.png"
espero "Administrador desactiva a Ana" C -token "$TOKEN_ADMIN" gestionar -id "$ID_ANA" -estado desactivada
rechazo "el MISMO token de Ana deja de servir (401)" "401" C -token "$TOKEN_ANA" listar

echo "== 5. Bloqueo tras 3 intentos fallidos =="
C -token "$TOKEN_ADMIN" gestionar -id "$ID_ANA" -estado activa >/dev/null
for _ in 1 2 3; do PI_CONTRASENA="mala-mala-mala" C login -correo ana@agencia.ec >/dev/null 2>&1 || true; done
rechazo "con la clave correcta sigue bloqueada" "401" env PI_CONTRASENA="Clave-de-ana-1" "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" login -correo ana@agencia.ec
espero "Administrador desbloquea a Ana" C -token "$TOKEN_ADMIN" desbloquear -id "$ID_ANA"
PI_CONTRASENA="Clave-de-ana-1" espero "Ana vuelve a iniciar sesión" C login -correo ana@agencia.ec

echo "== 6. Estadísticas (Administrador) =="
SALIDA="$(C -token "$TOKEN_ADMIN" estadisticas)"
grep -q "Eventos registrados" <<<"$SALIDA" && ok "estadísticas muestran el total" || mal "estadísticas"
grep -q "Camiseta 2026" <<<"$SALIDA" && ok "estadísticas por campaña" || mal "estadísticas por campaña"
grep -q "sede-a" <<<"$SALIDA" && ok "estadísticas por sede" || mal "estadísticas por sede"

echo "== 7. Rendimiento: 10 MB en menos de 10 s y 10 clientes simultáneos =="
# PNG válido de ~9,7 MB con píxeles aleatorios (no se comprime), generado al vuelo.
"$PY" - "$TMP/grande.png" <<'PY'
import os, struct, sys, zlib
ancho = alto = 1800
crudo = b"".join(b"\x00" + os.urandom(ancho * 3) for _ in range(alto))
def trozo(tipo, datos):
    cuerpo = tipo + datos
    return struct.pack(">I", len(datos)) + cuerpo + struct.pack(">I", zlib.crc32(cuerpo) & 0xFFFFFFFF)
png = b"\x89PNG\r\n\x1a\n" + trozo(b"IHDR", struct.pack(">IIBBBBB", ancho, alto, 8, 2, 0, 0, 0)) \
    + trozo(b"IDAT", zlib.compress(crudo, 0)) + trozo(b"IEND", b"")
open(sys.argv[1], "wb").write(png)
PY
espero "el PNG de prueba pesa menos de 10 MB" test "$(stat -c %s "$TMP/grande.png")" -lt 10485760
C -token "$TOKEN_ADMIN" gestionar -id 1 -campanas "Camiseta 2026" >/dev/null 2>&1 || true
medir_subida() { # imprime los milisegundos que tarda una subida
  local ini fin; ini=$(date +%s%N)
  C -token "$TOKEN_ADMIN" subir -archivo "$TMP/grande.png" -nombre "g$1" -campana "Camiseta 2026" -confidencialidad confidencial >/dev/null 2>&1 || { echo -1; return; }
  fin=$(date +%s%N); echo $(( (fin - ini) / 1000000 ))
}
UNA="$(medir_subida solo)"
[ "$UNA" -ge 0 ] && [ "$UNA" -lt 10000 ] && ok "subida de ~10 MB: ${UNA} ms (< 10 000 ms)" || mal "subida de 10 MB tardó ${UNA} ms"
SUBIDAS=()
for i in $(seq 1 10); do medir_subida "p$i" > "$TMP/t$i.txt" & SUBIDAS+=($!); done
# "wait" sin argumentos esperaría también a los servidores: se espera solo a las 10 subidas.
for pid in "${SUBIDAS[@]}"; do wait "$pid"; done
MAX=0; ERR=0
for i in $(seq 1 10); do t=$(cat "$TMP/t$i.txt"); [ "$t" -lt 0 ] && ERR=$((ERR+1)); [ "$t" -gt "$MAX" ] && MAX=$t; done
[ "$ERR" -eq 0 ] && ok "10 subidas simultáneas sin errores" || mal "$ERR de 10 subidas simultáneas fallaron"
[ "$MAX" -lt 10000 ] && ok "la más lenta de las 10 simultáneas: ${MAX} ms (< 10 000 ms)" || mal "subida simultánea lenta: ${MAX} ms"

echo "== 8. FastAPI no disponible =="
kill "$AUTH_PID"; wait "$AUTH_PID" 2>/dev/null || true
rechazo "con FastAPI caído se responde 503 controlado" "503" C -token "$TOKEN_ADMIN" listar
rechazo "login con FastAPI caído también da 503" "503" env PI_CONTRASENA="x-x-x-x-x-x" "$TMP/cliente" -addr "127.0.0.1:$PUERTO_GO" -ca "$TMP/certs/ca.pem" login -correo ana@agencia.ec
espero "el servidor Go sigue vivo (/salud)" salud "https://127.0.0.1:$PUERTO_GO/salud"
iniciar_auth
espero "al volver FastAPI, el mismo token funciona de nuevo" C -token "$TOKEN_ADMIN" listar

echo "== 9. Interfaz web =="
# web <ruta> [token]: pide una dirección por HTTPS (confiando en la CA del proyecto) e
# imprime "código|Content-Type|CSP|primeros caracteres del cuerpo".
web() {
  "$PY" - "https://127.0.0.1:$PUERTO_GO$1" "$TMP/certs/ca.pem" "${2:-}" <<'PY'
import ssl, sys, urllib.error, urllib.request
contexto = ssl.create_default_context(cafile=sys.argv[2])
contexto.verify_flags &= ~ssl.VERIFY_X509_STRICT   # Python 3.13+ es más estricto con certificados propios
peticion = urllib.request.Request(sys.argv[1])
if sys.argv[3]:
    peticion.add_header("Authorization", "Bearer " + sys.argv[3])
try:
    respuesta = urllib.request.urlopen(peticion, context=contexto, timeout=5)
except urllib.error.HTTPError as error:
    respuesta = error
cuerpo = respuesta.read(60).decode("utf-8", "replace").replace("\n", " ").replace("\x00", "")
print(respuesta.code, respuesta.headers.get("Content-Type", ""), respuesta.headers.get("Content-Security-Policy", ""), cuerpo, sep="|")
PY
}
[[ "$(web /)" == 200\|text/html*"script-src 'self'"* ]] && ok "la página principal se sirve con su política de seguridad (CSP)" || mal "página principal: $(web /)"
[[ "$(web /web/js/app.js)" == 200\|text/javascript* ]] && ok "el JavaScript se sirve con el tipo correcto" || mal "app.js: $(web /web/js/app.js)"
[[ "$(web /web/config.json)" == *'{"login_real":true}'* ]] && ok "la interfaz detecta el login real (FastAPI)" || mal "config.json: $(web /web/config.json)"
RECORRIDO="$(web /web/js/..%2f..%2f..%2fgo.mod)"
[[ -n "$RECORRIDO" && "$RECORRIDO" != 200\|* ]] && ok "no se puede salir de la carpeta de la interfaz" || mal "recorrido de rutas: $RECORRIDO"
[[ "$(web /imagenes)" == 401\|* ]] && ok "la API sigue exigiendo token aunque la interfaz sea pública" || mal "/imagenes sin token: $(web /imagenes)"
[[ "$(web /yo "$TOKEN_ADMIN")" == 200\|*Administrador* ]] && ok "/yo devuelve el usuario dueño del token" || mal "/yo con token: $(web /yo "$TOKEN_ADMIN")"
[[ "$(web /yo)" == 401\|* ]] && ok "/yo sin token es rechazado" || mal "/yo sin token: $(web /yo)"
ID_MINIATURA="$(C -token "$TOKEN_ADMIN" listar | awk 'NR==2{print $1}')"
[[ "$(web "/imagenes/$ID_MINIATURA/miniatura" "$TOKEN_ADMIN")" == 200\|image/jpeg\|* ]] && ok "la miniatura de la galería se entrega como JPEG" || mal "miniatura: $(web "/imagenes/$ID_MINIATURA/miniatura" "$TOKEN_ADMIN")"
[[ "$(web "/imagenes/$ID_MINIATURA/miniatura")" == 401\|* ]] && ok "la miniatura exige token" || mal "miniatura sin token: $(web "/imagenes/$ID_MINIATURA/miniatura")"

echo "== 10. Secretos =="
! grep -rq "Clave-de-ana-1\|$AUTH_ADMIN_CONTRASENA\|$TOKEN_ADMIN" "$TMP/datos" "$TMP/servidor.log" && ok "ni contraseñas ni tokens en el registro del servidor Go" || mal "secretos en los registros de Go"

echo
if [ "$FALLOS" -eq 0 ]; then echo "TODO OK"; else echo "$FALLOS comprobaciones fallaron"; exit 1; fi
