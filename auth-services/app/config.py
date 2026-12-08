"""Configuración del servicio, leída de variables de entorno.

Ninguna clave ni contraseña vive en el código ni en el repositorio: las
claves se generan al primer arranque dentro de AUTH_DATA_DIR (carpeta que
está en .gitignore).
"""
import os
from dataclasses import dataclass
from pathlib import Path


def _entero(nombre: str, por_defecto: int) -> int:
    """Lee una variable de entorno como número entero."""
    valor = os.environ.get(nombre)
    return int(valor) if valor else por_defecto


@dataclass(frozen=True)
class Configuracion:
    # Carpeta donde se guardan la base de datos SQLite y la clave de firma.
    directorio_datos: Path
    # Quién emite los tokens y para quién (se comprueban al verificar).
    emisor: str
    audiencia: str
    # Cuánto dura un token (minutos). Corto: si se roba, sirve poco tiempo.
    minutos_token: int
    # Regla de bloqueo (RF-SEC-06): 3 fallos seguidos bloquean 15 minutos.
    intentos_maximos: int
    minutos_bloqueo: int
    # Si es True, se toma la IP real del cliente de la cabecera X-Cliente-IP
    # que envía el servidor Go. Solo activar si ESTE servicio es alcanzable
    # únicamente desde el servidor Go (firewall de la VLAN 20).
    confiar_x_cliente_ip: bool

    @property
    def ruta_bd(self) -> Path:
        return self.directorio_datos / "usuarios.db"

    @property
    def ruta_clave_privada(self) -> Path:
        return self.directorio_datos / "jwt_ec_privada.pem"


def cargar_configuracion() -> Configuracion:
    """Arma la configuración leyendo las variables AUTH_*."""
    return Configuracion(
        directorio_datos=Path(os.environ.get("AUTH_DATA_DIR", "data")),
        emisor=os.environ.get("AUTH_EMISOR", "auth-services-pi"),
        audiencia=os.environ.get("AUTH_AUDIENCIA", "app-go-pi"),
        minutos_token=_entero("AUTH_MINUTOS_TOKEN", 30),
        intentos_maximos=_entero("AUTH_INTENTOS_MAXIMOS", 3),
        minutos_bloqueo=_entero("AUTH_MINUTOS_BLOQUEO", 15),
        confiar_x_cliente_ip=os.environ.get("AUTH_CONFIAR_X_CLIENTE_IP", "0") == "1",
    )
