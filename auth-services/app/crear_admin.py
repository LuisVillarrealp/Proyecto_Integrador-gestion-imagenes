"""Crea (o reactiva) la primera cuenta de Administrador.

Hace falta porque el registro público siempre crea Empleados pendientes: alguien
con rol Administrador tiene que existir para activar al resto.

Uso:
    AUTH_ADMIN_CONTRASENA='una-clave-larga' python -m app.crear_admin --correo admin@agencia.ec --nombre "Admin"
Si no se define AUTH_ADMIN_CONTRASENA, se pide por teclado (sin mostrarla).
"""
import argparse
import getpass
import os
import sqlite3
import sys

from .config import cargar_configuracion
from .db import BaseDeDatos
from .seguridad import hashear_contrasena, validar_politica_contrasena


def main() -> int:
    analizador = argparse.ArgumentParser(description="Crea el primer Administrador")
    analizador.add_argument("--correo", required=True)
    analizador.add_argument("--nombre", required=True)
    argumentos = analizador.parse_args()

    # La contraseña NO se recibe como argumento: quedaría en el historial de la terminal.
    contrasena = os.environ.get("AUTH_ADMIN_CONTRASENA") or getpass.getpass("Contraseña del administrador: ")
    problema = validar_politica_contrasena(contrasena)
    if problema:
        print(f"error: {problema}", file=sys.stderr)
        return 1

    bd = BaseDeDatos(cargar_configuracion().ruta_bd)
    correo = argumentos.correo.strip().lower()
    try:
        bd.crear_usuario(argumentos.nombre.strip(), correo, hashear_contrasena(contrasena),
                         rol="Administrador", estado="activa")
    except sqlite3.IntegrityError:
        print(f"error: el correo {correo} ya está registrado", file=sys.stderr)
        return 1
    bd.auditar("admin_creado", correo=correo, detalle="por línea de comandos")
    print(f"Administrador {correo} creado y activo.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
