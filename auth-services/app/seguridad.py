"""Contraseñas (bcrypt) y tokens JWT (ES256).

- bcrypt guarda la contraseña como un hash con "salt" aleatorio: dos usuarios
  con la misma contraseña tienen hashes distintos y el hash no se puede
  revertir (RF-SEC-05).
- El JWT se firma con una clave privada ECDSA P-256 (algoritmo ES256). Solo
  este servicio la tiene; quien reciba un token no puede fabricar otro.
"""
import os
import time
import uuid
from pathlib import Path

import bcrypt
import jwt
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec

from .config import Configuracion

# bcrypt solo mira los primeros 72 bytes: se rechazan contraseñas más largas
# en vez de truncarlas en silencio.
LARGO_MINIMO_CONTRASENA = 8
LARGO_MAXIMO_BYTES_CONTRASENA = 72


def validar_politica_contrasena(contrasena: str) -> str | None:
    """Devuelve un mensaje si la contraseña no cumple la política, o None si es válida."""
    if len(contrasena) < LARGO_MINIMO_CONTRASENA:
        return f"la contraseña debe tener al menos {LARGO_MINIMO_CONTRASENA} caracteres"
    if len(contrasena.encode("utf-8")) > LARGO_MAXIMO_BYTES_CONTRASENA:
        return f"la contraseña no puede superar {LARGO_MAXIMO_BYTES_CONTRASENA} bytes"
    return None


def hashear_contrasena(contrasena: str) -> str:
    """Convierte la contraseña en un hash bcrypt (con salt aleatorio incluido)."""
    return bcrypt.hashpw(contrasena.encode("utf-8"), bcrypt.gensalt()).decode("ascii")


def contrasena_correcta(contrasena: str, hash_guardado: str) -> bool:
    """Compara la contraseña con el hash guardado (comparación segura)."""
    try:
        return bcrypt.checkpw(contrasena.encode("utf-8"), hash_guardado.encode("ascii"))
    except ValueError:
        # Contraseña demasiado larga o hash dañado: no coincide.
        return False


# Hash de relleno: cuando el correo no existe se compara contra este hash para
# que la respuesta tarde lo mismo que con un correo real (evita adivinar qué
# correos están registrados midiendo el tiempo).
HASH_DE_RELLENO = hashear_contrasena("relleno-sin-uso")


class Firmador:
    """Crea y verifica los tokens JWT con la clave ECDSA del servicio."""

    def __init__(self, configuracion: Configuracion) -> None:
        self._config = configuracion
        self._clave_privada = self._cargar_o_crear_clave(configuracion.ruta_clave_privada)
        self._clave_publica = self._clave_privada.public_key()

    @staticmethod
    def _cargar_o_crear_clave(ruta: Path) -> ec.EllipticCurvePrivateKey:
        """Lee la clave del disco; si no existe, la genera (solo ocurre la primera vez)."""
        if ruta.exists():
            return serialization.load_pem_private_key(ruta.read_bytes(), password=None)
        ruta.parent.mkdir(parents=True, exist_ok=True)
        clave = ec.generate_private_key(ec.SECP256R1())
        pem = clave.private_bytes(
            serialization.Encoding.PEM,
            serialization.PrivateFormat.PKCS8,
            serialization.NoEncryption(),
        )
        # Se crea con permisos 600: solo el dueño puede leerla.
        descriptor = os.open(ruta, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(descriptor, "wb") as archivo:
            archivo.write(pem)
        return clave

    def clave_publica_pem(self) -> str:
        """Clave pública en PEM, para quien quiera verificar tokens por su cuenta."""
        return self._clave_publica.public_bytes(
            serialization.Encoding.PEM,
            serialization.PublicFormat.SubjectPublicKeyInfo,
        ).decode("ascii")

    def emitir(self, id_usuario: int, nombre: str, rol: str, campanas: list[str]) -> tuple[str, int]:
        """Crea un token con identidad, rol, campañas y expiración. Devuelve (token, segundos)."""
        ahora = int(time.time())
        segundos = self._config.minutos_token * 60
        contenido = {
            "iss": self._config.emisor,
            "aud": self._config.audiencia,
            "sub": str(id_usuario),     # identidad
            "nombre": nombre,
            "rol": rol,                 # Empleado o Administrador
            "campanas": campanas,
            "iat": ahora,               # cuándo se emitió
            "exp": ahora + segundos,    # cuándo vence
            "jti": uuid.uuid4().hex,    # identificador único del token
        }
        token = jwt.encode(contenido, self._clave_privada, algorithm="ES256")
        return token, segundos

    def verificar(self, token: str) -> dict:
        """Comprueba firma, emisor, audiencia y expiración. Lanza jwt.PyJWTError si algo falla.

        Se fija el algoritmo ES256: así nadie puede enviar un token con
        "alg: none" ni cambiar el algoritmo para saltarse la firma.
        """
        return jwt.decode(
            token,
            self._clave_publica,
            algorithms=["ES256"],
            audience=self._config.audiencia,
            issuer=self._config.emisor,
            options={"require": ["exp", "iat", "sub", "iss", "aud"]},
        )
