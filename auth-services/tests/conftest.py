"""Preparación común de las pruebas: cada prueba usa su propia base de datos temporal."""
import sys
from pathlib import Path

import pytest
from fastapi.testclient import TestClient

# Permite "import app" ejecutando pytest desde auth-services/.
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from app.config import Configuracion  # noqa: E402
from app.main import crear_app  # noqa: E402
from app.db import BaseDeDatos  # noqa: E402
from app.seguridad import hashear_contrasena  # noqa: E402

CONTRASENA = "clave-de-prueba-1"


@pytest.fixture()
def configuracion(tmp_path) -> Configuracion:
    return Configuracion(
        directorio_datos=tmp_path,
        emisor="auth-test",
        audiencia="app-test",
        minutos_token=30,
        intentos_maximos=3,
        minutos_bloqueo=15,
        confiar_x_cliente_ip=True,
    )


@pytest.fixture()
def cliente(configuracion) -> TestClient:
    return TestClient(crear_app(configuracion))


@pytest.fixture()
def bd(configuracion) -> BaseDeDatos:
    return BaseDeDatos(configuracion.ruta_bd)


def crear_admin(bd: BaseDeDatos, correo="admin@agencia.ec") -> str:
    """Inserta un administrador activo directamente en la base de datos."""
    bd.crear_usuario("Admin", correo, hashear_contrasena(CONTRASENA), rol="Administrador", estado="activa")
    return correo


def token_de(cliente: TestClient, correo: str, contrasena: str = CONTRASENA) -> str:
    respuesta = cliente.post("/login", json={"correo": correo, "contrasena": contrasena})
    assert respuesta.status_code == 200, respuesta.text
    return respuesta.json()["token"]


def cabecera(token: str) -> dict:
    return {"Authorization": f"Bearer {token}"}
