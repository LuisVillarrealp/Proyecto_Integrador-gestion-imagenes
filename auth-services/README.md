# auth-services — Servicio de autenticación (FastAPI)

Servicio de referencia del Proyecto Integrador. Registra usuarios, inicia sesión,
emite tokens **JWT** y administra roles y campañas. El servidor Go (`app-go/`) le
pregunta en cada petición quién es el dueño del token.

> Estado: implementación completa de referencia con 24 pruebas automáticas.
> Si el equipo prefiere conservar otra versión de FastAPI, basta con respetar el
> **contrato** de la sección siguiente: el servidor Go no cambia.

## Contrato (lo único que Go necesita de este servicio)

| Método y ruta | Quién | Qué hace | Respuestas |
|---|---|---|---|
| `POST /registro` | público | Crea una cuenta `Empleado` en estado `pendiente` (CU-04) | `201`, `400` contraseña débil, `409` correo repetido, `422` formato |
| `POST /login` | público | Valida credenciales y entrega el token (CU-05) | `200 {token, tipo, expira_en}`, `401` genérico |
| `POST /verificar` | Go, en cada petición | Dice quién es el dueño del token **hoy** | `200 {id, nombre, rol, campanas}`, `401` |
| `GET /usuarios` | Administrador | Lista cuentas (nunca el hash) | `200`, `403` |
| `PATCH /usuarios/{id}` | Administrador | Cambia `estado`, `rol` o `campanas` (CU-06) | `200`, `400`, `403`, `404` |
| `POST /usuarios/{id}/desbloquear` | Administrador | Levanta un bloqueo antes de tiempo | `200`, `403`, `404` |
| `GET /auditoria` | Administrador | Eventos de seguridad | `200`, `403` |
| `GET /salud`, `GET /clave-publica` | público | Estado del servicio; clave pública ES256 | `200` |

El token viaja **solo** en `Authorization: Bearer <token>`, nunca en la URL.
Los errores de FastAPI llevan `{"detail": "mensaje"}`; Go los traduce a `{"error": "mensaje"}`.

## Decisiones de seguridad (y a qué riesgo del documento firmado responden)

| Riesgo | Medida |
|---|---|
| Fuerza bruta | 3 fallos seguidos bloquean 15 minutos, contados por **(correo, IP)** para que un atacante no pueda dejar fuera a la víctima desde otra IP. Se desbloquea solo o lo hace el Administrador. |
| Robo de la base de contraseñas | **bcrypt** con salt aleatorio; política mínima de 8 caracteres y máximo 72 bytes (límite de bcrypt, se rechaza en vez de truncar). Nunca se guardan contraseñas en texto plano ni reversibles. |
| Acceso sin permiso | Roles `Empleado`/`Administrador`; cuentas nuevas quedan `pendiente`; el rol y las campañas se leen de la base en cada `/verificar`, así que los cambios y las desactivaciones valen **de inmediato**. Un Administrador no puede quitarse a sí mismo el acceso. |
| Intercepción | Se ejecuta con HTTPS (uvicorn `--ssl-*`) con la CA del proyecto. |
| Enumeración de usuarios | Todos los fallos de login devuelven el mismo `401` y el mismo mensaje; si el correo no existe se compara contra un hash de relleno para tardar lo mismo. |
| Tokens | JWT **ES256** (clave privada ECDSA P-256 solo en este servicio), 30 min, con `iss`, `aud`, `sub`, `rol`, `campanas`, `iat`, `exp`, `jti`. Se fija el algoritmo al verificar (no vale `alg: none`). |
| Trazabilidad | Tabla `auditoria` (registro, login ok/fallo, bloqueo, accesos denegados). Nunca contiene contraseñas ni tokens. |

**Nunca se publican:** `data/` (base de datos y clave privada de firma), certificados
ni claves. Todo eso está en `.gitignore`. La clave de firma se genera sola la primera
vez que arranca el servicio, con permisos `600`.

## Ejecutar

```bash
cd auth-services
python3 -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt

# 1) Primer Administrador (la contraseña NO va como argumento):
AUTH_ADMIN_CONTRASENA='una-clave-larga-1' python -m app.crear_admin --correo admin@agencia.ec --nombre "Admin"

# 2) Certificados (una sola vez, desde app-go/). Un mismo certificado sirve para ambos servidores:
bash ../app-go/scripts/gen-certs.sh ../certs 10.10.0.50 10.10.0.51 localhost 127.0.0.1

# 3) Arrancar con HTTPS:
uvicorn app.main:crear_app --factory --host 0.0.0.0 --port 9443 \
  --ssl-keyfile ../certs/servidor.key --ssl-certfile ../certs/servidor.pem
```

Luego el servidor Go se conecta con:

```bash
bin/servidor -addr :8443 -cert certs/servidor.pem -key certs/servidor.key \
  -auth-url https://10.10.0.51:9443 -auth-ca certs/ca.pem
```

### Variables de entorno

| Variable | Por defecto | Descripción |
|---|---|---|
| `AUTH_DATA_DIR` | `data` | Carpeta de la base de datos y la clave de firma |
| `AUTH_MINUTOS_TOKEN` | `30` | Vida del token |
| `AUTH_INTENTOS_MAXIMOS` | `3` | Fallos antes de bloquear |
| `AUTH_MINUTOS_BLOQUEO` | `15` | Duración del bloqueo |
| `AUTH_EMISOR`, `AUTH_AUDIENCIA` | `auth-services-pi`, `app-go-pi` | Se comprueban al verificar |
| `AUTH_CONFIAR_X_CLIENTE_IP` | `0` | `1` solo si **únicamente** el servidor Go puede alcanzar este servicio (firewall de la VLAN 20): toma la IP real de la cabecera `X-Cliente-IP` que Go fija con la IP de la conexión |

## Pruebas

```bash
pytest -q          # 24 pruebas: registro, login, bloqueo, JWT, roles, auditoría
```

La prueba de extremo a extremo con el servidor y el cliente Go reales está en
`app-go/scripts/e2e-auth.sh`.

## Limitaciones conocidas

- SQLite y un solo proceso: suficiente para el prototipo (10 clientes simultáneos); para más carga se cambia por PostgreSQL manteniendo `db.py`.
- Sin cierre de sesión (`logout`) ni lista de tokens revocados: la vida corta (30 min) y la verificación en cada petición (cuenta desactivada = token inútil) cubren el caso.
- Sin recuperación de contraseña por correo.
- `email-validator` rechaza dominios reservados como `.test`; use dominios reales o `.ec` en las pruebas.


## Créditos, licencias y uso de IA

Librerías de terceros que usa este servicio (las versiones mínimas están en `requirements.txt`):

| Librería | Para qué se usa | Licencia |
|---|---|---|
| FastAPI | Rutas y validación de datos | MIT |
| uvicorn | Servidor, con HTTPS | BSD-3-Clause |
| PyJWT (con `cryptography`) | Crear y verificar tokens JWT ES256 | MIT (`cryptography`: Apache-2.0 o BSD-3-Clause) |
| bcrypt | Hash de contraseñas con salt | Apache-2.0 |
| email-validator | Validar el formato del correo | Unlicense |
| pytest, httpx | Solo para las pruebas | MIT, BSD-3-Clause |

Licencia del proyecto: GPL-3.0 (ver `LICENSE` en la raíz del repositorio).

**Declaración de uso de inteligencia artificial:** se utilizó Claude (Anthropic) como asistente para proponer el diseño, generar y corregir el código de este servicio, escribir sus pruebas y redactar esta documentación. El equipo revisó, ejecutó y probó el código entregado y es capaz de explicarlo.
