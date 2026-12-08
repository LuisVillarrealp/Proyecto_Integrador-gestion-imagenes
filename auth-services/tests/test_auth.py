"""Pruebas del servicio de autenticación. Cada una cita el requisito que verifica."""
import sqlite3
import time

import jwt
import pytest

from app.seguridad import Firmador
from tests.conftest import CONTRASENA, cabecera, crear_admin, token_de


def registrar(cliente, correo="ana@agencia.ec", contrasena=CONTRASENA, nombre="Ana"):
    return cliente.post("/registro", json={"nombre": nombre, "correo": correo, "contrasena": contrasena})


def activar(cliente, bd, id_usuario, admin_correo="admin@agencia.ec"):
    token = token_de(cliente, admin_correo)
    return cliente.patch(f"/usuarios/{id_usuario}", json={"estado": "activa"}, headers=cabecera(token))


# ---------- RF-SEC-01: registro ----------

def test_registro_crea_empleado_pendiente(cliente):
    respuesta = registrar(cliente)
    assert respuesta.status_code == 201
    cuerpo = respuesta.json()
    assert cuerpo["rol"] == "Empleado" and cuerpo["estado"] == "pendiente"
    assert "hash" not in cuerpo and "contrasena" not in cuerpo


def test_registro_rechaza_correo_duplicado_y_formato_invalido(cliente):
    assert registrar(cliente).status_code == 201
    assert registrar(cliente).status_code == 409
    assert registrar(cliente, correo="ANA@agencia.ec").status_code == 409   # mayúsculas no engañan
    assert registrar(cliente, correo="no-es-un-correo").status_code == 422


# ---------- RF-SEC-05: contraseñas ----------

def test_contrasena_corta_es_rechazada(cliente):
    respuesta = registrar(cliente, contrasena="corta")
    assert respuesta.status_code == 400
    assert "8 caracteres" in respuesta.json()["detail"]


def test_contrasena_se_guarda_con_bcrypt_y_hashes_distintos(cliente, bd):
    registrar(cliente, correo="a@agencia.ec")
    registrar(cliente, correo="b@agencia.ec")         # misma contraseña
    hash_a = bd.usuario_por_correo("a@agencia.ec")["hash"]
    hash_b = bd.usuario_por_correo("b@agencia.ec")["hash"]
    assert hash_a.startswith("$2") and CONTRASENA not in hash_a   # bcrypt, no texto plano
    assert hash_a != hash_b                                       # salt distinto


# ---------- RF-SEC-02: login ----------

def test_cuenta_pendiente_no_puede_iniciar_sesion(cliente, bd):
    registrar(cliente)
    respuesta = cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA})
    assert respuesta.status_code == 401


def test_login_correcto_tras_activar(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    assert activar(cliente, bd, id_ana).status_code == 200
    respuesta = cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA})
    assert respuesta.status_code == 200
    assert respuesta.json()["tipo"] == "Bearer"


def test_mensaje_generico_no_revela_que_dato_fallo(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    mala_clave = cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": "otra-clave-xx"})
    no_existe = cliente.post("/login", json={"correo": "nadie@agencia.ec", "contrasena": CONTRASENA})
    assert mala_clave.status_code == no_existe.status_code == 401
    assert mala_clave.json() == no_existe.json()


# ---------- RF-SEC-04: JWT ----------

def test_token_contiene_identidad_rol_campanas_y_expiracion(cliente, bd, configuracion):
    crear_admin(bd)
    token = token_de(cliente, "admin@agencia.ec")
    datos = Firmador(configuracion).verificar(token)
    assert datos["rol"] == "Administrador" and datos["sub"] and datos["exp"] > time.time()
    assert datos["iss"] == "auth-test" and datos["aud"] == "app-test"


def test_token_alterado_o_vencido_o_inexistente_es_rechazado(cliente, bd, configuracion):
    crear_admin(bd)
    token = token_de(cliente, "admin@agencia.ec")
    assert cliente.post("/verificar", headers=cabecera(token)).status_code == 200
    assert cliente.post("/verificar", headers=cabecera(token[:-3] + "abc")).status_code == 401   # alterado
    assert cliente.post("/verificar").status_code == 401                                         # inexistente
    assert cliente.post("/verificar", headers={"Authorization": "Basic xx"}).status_code == 401
    # Vencido: se firma un token con la clave real pero con exp en el pasado.
    firmador = Firmador(configuracion)
    vencido = jwt.encode(
        {"iss": "auth-test", "aud": "app-test", "sub": "1", "iat": 1, "exp": 2},
        firmador._clave_privada, algorithm="ES256",
    )
    assert cliente.post("/verificar", headers=cabecera(vencido)).status_code == 401


def test_token_sin_firma_alg_none_es_rechazado(cliente, bd):
    crear_admin(bd)
    falso = jwt.encode({"sub": "1", "iss": "auth-test", "aud": "app-test", "exp": int(time.time()) + 600},
                       key="", algorithm="none")
    assert cliente.post("/verificar", headers=cabecera(falso)).status_code == 401


def test_token_en_la_url_no_sirve(cliente, bd):
    crear_admin(bd)
    token = token_de(cliente, "admin@agencia.ec")
    assert cliente.post(f"/verificar?token={token}").status_code == 401   # RNF-NET-03


def test_verificar_devuelve_rol_y_campanas_actuales(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    token_ana = token_de(cliente, "ana@agencia.ec")
    assert cliente.post("/verificar", headers=cabecera(token_ana)).json()["campanas"] == []
    admin = cabecera(token_de(cliente, "admin@agencia.ec"))
    cliente.patch(f"/usuarios/{id_ana}", json={"campanas": ["Camiseta 2026", " Redes ", "redes"]}, headers=admin)
    # El MISMO token ahora refleja las campañas nuevas (y sin repetidas).
    assert cliente.post("/verificar", headers=cabecera(token_ana)).json()["campanas"] == ["Camiseta 2026", "Redes"]


# ---------- RF-SEC-06: bloqueo ----------

def test_tres_fallos_bloquean_y_el_cuarto_con_clave_correcta_se_rechaza(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    mala = {"correo": "ana@agencia.ec", "contrasena": "clave-equivocada"}
    for _ in range(3):
        assert cliente.post("/login", json=mala).status_code == 401
    buena = cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA})
    assert buena.status_code == 401                      # bloqueada aunque la clave sea correcta
    tipos = [f["tipo"] for f in bd.listar_auditoria(50)]
    assert tipos.count("login_fallo") == 3 and "bloqueo" in tipos and "login_bloqueado" in tipos


def test_bloqueo_expira_a_los_15_minutos(cliente, bd, monkeypatch):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    for _ in range(3):
        cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": "clave-equivocada"})
    ahora = time.time()
    monkeypatch.setattr(time, "time", lambda: ahora + 16 * 60)
    respuesta = cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA})
    assert respuesta.status_code == 200


def test_el_bloqueo_es_por_ip(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    atacante = {"X-Cliente-IP": "10.10.1.99"}
    for _ in range(3):
        cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": "mala-mala-1"}, headers=atacante)
    desde_otra_ip = cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA},
                                 headers={"X-Cliente-IP": "10.10.0.20"})
    assert desde_otra_ip.status_code == 200      # la víctima legítima no queda fuera


def test_administrador_desbloquea_antes_de_tiempo(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    for _ in range(3):
        cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": "clave-equivocada"})
    admin = cabecera(token_de(cliente, "admin@agencia.ec"))
    assert cliente.post(f"/usuarios/{id_ana}/desbloquear", headers=admin).status_code == 200
    assert cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA}).status_code == 200


# ---------- RF-SEC-03 y RF-SEC-07: gestión y control por rol ----------

def test_empleado_no_puede_administrar_y_el_intento_queda_registrado(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    token_ana = token_de(cliente, "ana@agencia.ec")
    for ruta in ("/usuarios", "/auditoria"):
        assert cliente.get(ruta, headers=cabecera(token_ana)).status_code == 403
    assert cliente.patch(f"/usuarios/{id_ana}", json={"rol": "Administrador"},
                         headers=cabecera(token_ana)).status_code == 403
    assert "acceso_denegado" in [f["tipo"] for f in bd.listar_auditoria(50)]


def test_cuenta_desactivada_pierde_el_acceso_de_inmediato(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    activar(cliente, bd, id_ana)
    token_ana = token_de(cliente, "ana@agencia.ec")
    assert cliente.post("/verificar", headers=cabecera(token_ana)).status_code == 200
    admin = cabecera(token_de(cliente, "admin@agencia.ec"))
    cliente.patch(f"/usuarios/{id_ana}", json={"estado": "desactivada"}, headers=admin)
    assert cliente.post("/verificar", headers=cabecera(token_ana)).status_code == 401   # mismo token, ya no vale
    assert cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": CONTRASENA}).status_code == 401


def test_administrador_no_puede_quitarse_el_acceso_a_si_mismo(cliente, bd):
    correo = crear_admin(bd)
    id_admin = bd.usuario_por_correo(correo)["id"]
    admin = cabecera(token_de(cliente, correo))
    assert cliente.patch(f"/usuarios/{id_admin}", json={"estado": "desactivada"}, headers=admin).status_code == 400
    assert cliente.patch(f"/usuarios/{id_admin}", json={"rol": "Empleado"}, headers=admin).status_code == 400


def test_cambio_de_rol_y_validaciones_de_la_gestion(cliente, bd):
    crear_admin(bd)
    id_ana = registrar(cliente).json()["id"]
    admin = cabecera(token_de(cliente, "admin@agencia.ec"))
    assert cliente.patch(f"/usuarios/{id_ana}", json={"rol": "Administrador"}, headers=admin).json()["rol"] == "Administrador"
    assert cliente.patch(f"/usuarios/{id_ana}", json={"rol": "Superusuario"}, headers=admin).status_code == 422
    assert cliente.patch(f"/usuarios/{id_ana}", json={}, headers=admin).status_code == 400
    assert cliente.patch("/usuarios/9999", json={"estado": "activa"}, headers=admin).status_code == 404


def test_lista_de_usuarios_nunca_incluye_hashes(cliente, bd):
    crear_admin(bd)
    registrar(cliente)
    lista = cliente.get("/usuarios", headers=cabecera(token_de(cliente, "admin@agencia.ec"))).json()
    assert len(lista) == 2 and all("hash" not in u for u in lista)


def test_auditoria_no_guarda_contrasenas_ni_tokens(cliente, bd):
    crear_admin(bd)
    registrar(cliente)
    cliente.post("/login", json={"correo": "ana@agencia.ec", "contrasena": "texto-secreto-xyz"})
    token = token_de(cliente, "admin@agencia.ec")
    volcado = str(cliente.get("/auditoria", headers=cabecera(token)).json())
    assert "texto-secreto-xyz" not in volcado and CONTRASENA not in volcado and token not in volcado


def test_salud_y_clave_publica(cliente):
    assert cliente.get("/salud").json() == {"estado": "ok"}
    assert cliente.get("/clave-publica").text.startswith("-----BEGIN PUBLIC KEY-----")


def test_la_clave_privada_se_crea_una_vez_con_permisos_restringidos(configuracion):
    Firmador(configuracion)
    ruta = configuracion.ruta_clave_privada
    contenido = ruta.read_bytes()
    assert ruta.stat().st_mode & 0o077 == 0         # solo el dueño puede leerla
    Firmador(configuracion)
    assert ruta.read_bytes() == contenido           # no se regenera
