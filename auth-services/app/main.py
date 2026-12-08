"""Rutas del servicio de autenticación.

Quién llama a qué:
  - Cualquier persona (a través del servidor Go):  POST /registro, POST /login
  - El servidor Go, en cada petición:               POST /verificar
  - Un Administrador (CU-06):                       GET /usuarios, PATCH /usuarios/{id},
                                                    POST /usuarios/{id}/desbloquear, GET /auditoria
"""
import ipaddress
import json
import sqlite3
import time
from typing import Literal

import jwt
from fastapi import Depends, FastAPI, Header, HTTPException, Request, Response
from pydantic import BaseModel, EmailStr, Field

from .config import Configuracion, cargar_configuracion
from .db import BaseDeDatos
from .seguridad import (
    HASH_DE_RELLENO,
    Firmador,
    contrasena_correcta,
    hashear_contrasena,
    validar_politica_contrasena,
)

ROLES = ("Empleado", "Administrador")
ESTADOS = ("pendiente", "activa", "desactivada")

# Mensaje único para cualquier fallo de inicio de sesión: no revela si el
# correo existe, si la contraseña falló, si la cuenta está pendiente o bloqueada.
MENSAJE_LOGIN_GENERICO = "credenciales inválidas o cuenta no disponible"


# ---------- Formas de los datos (pydantic valida automáticamente) ----------

class RegistroEntrada(BaseModel):
    nombre: str = Field(min_length=2, max_length=100)
    correo: EmailStr
    contrasena: str = Field(max_length=200)


class LoginEntrada(BaseModel):
    # Se usa str (no EmailStr) a propósito: un correo mal escrito debe dar el
    # mismo mensaje genérico que una contraseña mala.
    correo: str = Field(max_length=254)
    contrasena: str = Field(max_length=200)


class ActualizarUsuario(BaseModel):
    estado: Literal["pendiente", "activa", "desactivada"] | None = None
    rol: Literal["Empleado", "Administrador"] | None = None
    campanas: list[str] | None = Field(default=None, max_length=50)


def _publico(fila: sqlite3.Row) -> dict:
    """Datos de un usuario que se pueden mostrar (nunca el hash)."""
    return {
        "id": fila["id"],
        "nombre": fila["nombre"],
        "correo": fila["correo"],
        "rol": fila["rol"],
        "estado": fila["estado"],
        "campanas": json.loads(fila["campanas"]),
    }


def crear_app(configuracion: Configuracion | None = None) -> FastAPI:
    """Construye la aplicación. Se usa una función para poder crear una app
    distinta (con su propia base de datos) en cada prueba."""
    config = configuracion or cargar_configuracion()
    bd = BaseDeDatos(config.ruta_bd)
    firmador = Firmador(config)
    app = FastAPI(title="Servicio de autenticación - Proyecto Integrador", version="1.0")

    # ---------- utilidades internas ----------

    def ip_del_cliente(peticion: Request) -> str:
        """IP de quien intenta iniciar sesión (para el bloqueo por IP).

        Detrás del servidor Go, la IP que ve FastAPI es la de Go. Si está
        activada AUTH_CONFIAR_X_CLIENTE_IP, se usa la que Go reenvía.
        """
        if config.confiar_x_cliente_ip:
            reenviada = peticion.headers.get("x-cliente-ip", "").strip()
            try:
                return str(ipaddress.ip_address(reenviada))
            except ValueError:
                pass
        return peticion.client.host if peticion.client else "desconocida"

    def extraer_token(authorization: str | None) -> str:
        """Saca el token de 'Authorization: Bearer <token>' (RNF-NET-03: nunca por la URL)."""
        if not authorization:
            raise HTTPException(401, "token ausente")
        esquema, _, token = authorization.partition(" ")
        if esquema.lower() != "bearer" or not token.strip():
            raise HTTPException(401, "token ausente")
        return token.strip()

    def usuario_autenticado(
        peticion: Request, authorization: str | None = Header(default=None)
    ) -> sqlite3.Row:
        """Dependencia: exige un token válido y una cuenta que siga activa.

        Se vuelve a leer al usuario de la base de datos en cada petición: si el
        Administrador desactiva una cuenta, pierde el acceso de inmediato
        aunque su token no haya vencido (RF-SEC-03).
        """
        token = extraer_token(authorization)
        try:
            datos = firmador.verificar(token)
        except jwt.PyJWTError:
            bd.auditar("token_rechazado", ip=ip_del_cliente(peticion), detalle=peticion.url.path)
            raise HTTPException(401, "token inválido o expirado")
        fila = bd.usuario_por_id(int(datos["sub"]))
        if fila is None or fila["estado"] != "activa":
            bd.auditar("token_rechazado", ip=ip_del_cliente(peticion), detalle="cuenta no activa")
            raise HTTPException(401, "token inválido o expirado")
        return fila

    def administrador(
        peticion: Request, usuario: sqlite3.Row = Depends(usuario_autenticado)
    ) -> sqlite3.Row:
        """Dependencia: además de autenticado, debe ser Administrador (RF-SEC-07)."""
        if usuario["rol"] != "Administrador":
            bd.auditar("acceso_denegado", correo=usuario["correo"], ip=ip_del_cliente(peticion),
                       detalle=f"{peticion.method} {peticion.url.path}")
            raise HTTPException(403, "solo el Administrador puede hacer esto")
        return usuario

    @app.middleware("http")
    async def sin_cache(peticion: Request, siguiente):
        """Las respuestas con tokens o datos de usuarios nunca se guardan en caché."""
        respuesta = await siguiente(peticion)
        respuesta.headers["Cache-Control"] = "no-store"
        respuesta.headers["X-Content-Type-Options"] = "nosniff"
        return respuesta

    # ---------- rutas públicas ----------

    @app.get("/salud")
    def salud() -> dict:
        """Responde si el servicio está vivo (la usa el servidor Go y las pruebas de red)."""
        return {"estado": "ok"}

    @app.post("/registro", status_code=201)
    def registro(datos: RegistroEntrada, peticion: Request) -> dict:
        """CU-04: crea una cuenta con rol Empleado y estado pendiente (RF-SEC-01)."""
        problema = validar_politica_contrasena(datos.contrasena)
        if problema:
            raise HTTPException(400, problema)
        correo = datos.correo.lower()
        try:
            id_nuevo = bd.crear_usuario(datos.nombre.strip(), correo, hashear_contrasena(datos.contrasena))
        except sqlite3.IntegrityError:
            raise HTTPException(409, "ese correo ya está registrado")
        bd.auditar("registro", correo=correo, ip=ip_del_cliente(peticion))
        return _publico(bd.usuario_por_id(id_nuevo))

    @app.post("/login")
    def login(datos: LoginEntrada, peticion: Request) -> dict:
        """CU-05: valida las credenciales y entrega un token JWT (RF-SEC-02, RF-SEC-06)."""
        correo = datos.correo.strip().lower()
        ip = ip_del_cliente(peticion)
        ahora = int(time.time())

        # 1. ¿Está bloqueado este correo desde esta IP?
        estado = bd.estado_intentos(correo, ip)
        if estado and estado["bloqueado_hasta"] > ahora:
            bd.auditar("login_bloqueado", correo=correo, ip=ip, detalle="intento durante el bloqueo")
            raise HTTPException(401, MENSAJE_LOGIN_GENERICO)

        # 2. Comprobar la contraseña. Si el correo no existe se compara contra
        # un hash de relleno para tardar lo mismo.
        fila = bd.usuario_por_correo(correo)
        hash_a_comparar = fila["hash"] if fila else HASH_DE_RELLENO
        contrasena_ok = contrasena_correcta(datos.contrasena, hash_a_comparar) and fila is not None

        if not contrasena_ok:
            _registrar_fallo(bd, config, correo, ip, estado, ahora)
            raise HTTPException(401, MENSAJE_LOGIN_GENERICO)

        # 3. Contraseña correcta, pero la cuenta debe estar activa.
        if fila["estado"] != "activa":
            bd.auditar("login_cuenta_no_activa", correo=correo, ip=ip, detalle=fila["estado"])
            raise HTTPException(401, MENSAJE_LOGIN_GENERICO)

        # 4. Todo bien: se reinicia el contador y se emite el token.
        bd.borrar_intentos(correo, ip)
        token, segundos = firmador.emitir(
            fila["id"], fila["nombre"], fila["rol"], json.loads(fila["campanas"])
        )
        bd.auditar("login_ok", correo=correo, ip=ip)
        return {"token": token, "tipo": "Bearer", "expira_en": segundos}

    @app.get("/clave-publica")
    def clave_publica() -> Response:
        """Clave pública ES256 (PEM). No es secreta: sirve para verificar tokens."""
        return Response(firmador.clave_publica_pem(), media_type="application/x-pem-file")

    # ---------- ruta que usa el servidor Go ----------

    @app.post("/verificar")
    def verificar(usuario: sqlite3.Row = Depends(usuario_autenticado)) -> dict:
        """Dice quién es el dueño del token. El servidor Go la llama en cada petición.

        Devuelve el rol y las campañas ACTUALES de la base de datos, no los que
        tenía el token al emitirse: un cambio del Administrador vale de inmediato.
        """
        return {
            "id": str(usuario["id"]),
            "nombre": usuario["nombre"],
            "rol": usuario["rol"],
            "campanas": json.loads(usuario["campanas"]),
        }

    # ---------- administración (CU-06) ----------

    @app.get("/usuarios")
    def listar_usuarios(_: sqlite3.Row = Depends(administrador)) -> list[dict]:
        return [_publico(f) for f in bd.listar_usuarios()]

    @app.patch("/usuarios/{id_usuario}")
    def actualizar_usuario(id_usuario: int, cambios: ActualizarUsuario, peticion: Request,
                           admin: sqlite3.Row = Depends(administrador)) -> dict:
        """Activa o desactiva cuentas, cambia el rol y asigna campañas (RF-SEC-03, RF-SW-07)."""
        objetivo = bd.usuario_por_id(id_usuario)
        if objetivo is None:
            raise HTTPException(404, "usuario no encontrado")
        if cambios.estado is None and cambios.rol is None and cambios.campanas is None:
            raise HTTPException(400, "indique al menos un cambio: estado, rol o campanas")
        # Un administrador no se quita a sí mismo el acceso (evita dejar el sistema sin administrador).
        if objetivo["id"] == admin["id"] and (
            (cambios.estado and cambios.estado != "activa") or (cambios.rol and cambios.rol != "Administrador")
        ):
            raise HTTPException(400, "no puede quitarse a sí mismo el acceso de administrador")
        campanas = None
        if cambios.campanas is not None:
            # Se quitan espacios, vacías y repetidas, conservando el orden.
            vistas: list[str] = []
            for campana in (c.strip() for c in cambios.campanas):
                if campana and campana.lower() not in (v.lower() for v in vistas):
                    vistas.append(campana)
            campanas = vistas
        bd.actualizar_usuario(id_usuario, cambios.estado, cambios.rol, campanas)
        bd.auditar("usuario_modificado", correo=objetivo["correo"], ip=ip_del_cliente(peticion),
                   detalle=f"por {admin['correo']}: {cambios.model_dump(exclude_none=True)}")
        return _publico(bd.usuario_por_id(id_usuario))

    @app.post("/usuarios/{id_usuario}/desbloquear")
    def desbloquear(id_usuario: int, peticion: Request,
                    admin: sqlite3.Row = Depends(administrador)) -> dict:
        """El Administrador levanta el bloqueo antes de los 15 minutos (RF-SEC-06)."""
        objetivo = bd.usuario_por_id(id_usuario)
        if objetivo is None:
            raise HTTPException(404, "usuario no encontrado")
        bd.borrar_intentos(objetivo["correo"])
        bd.auditar("desbloqueo", correo=objetivo["correo"], ip=ip_del_cliente(peticion),
                   detalle=f"por {admin['correo']}")
        return {"mensaje": "cuenta desbloqueada", "id": id_usuario}

    @app.get("/auditoria")
    def auditoria(limite: int = 100, _: sqlite3.Row = Depends(administrador)) -> list[dict]:
        """Eventos de seguridad: registros, logins, fallos, bloqueos y accesos denegados."""
        limite = max(1, min(limite, 1000))
        return [dict(f) for f in bd.listar_auditoria(limite)]

    return app


def _registrar_fallo(bd: BaseDeDatos, config: Configuracion, correo: str, ip: str,
                     estado: sqlite3.Row | None, ahora: int) -> None:
    """Suma un intento fallido; al llegar al máximo bloquea por 15 minutos."""
    fallos = (estado["fallos"] if estado else 0) + 1
    if fallos >= config.intentos_maximos:
        bd.guardar_intentos(correo, ip, 0, ahora + config.minutos_bloqueo * 60)
        bd.auditar("bloqueo", correo=correo, ip=ip,
                   detalle=f"{fallos} intentos fallidos: bloqueada {config.minutos_bloqueo} min")
    else:
        bd.guardar_intentos(correo, ip, fallos, 0)
    bd.auditar("login_fallo", correo=correo, ip=ip, detalle=f"intento {fallos} de {config.intentos_maximos}")


# Cómo se arranca (ver README): uvicorn app.main:crear_app --factory
# "--factory" le dice a uvicorn que llame a crear_app() para obtener la aplicación.
# No se crea la app al importar el módulo, así las pruebas usan su propia base de datos.
