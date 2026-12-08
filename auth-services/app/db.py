"""Base de datos SQLite del servicio: usuarios, intentos de login y auditoría.

Se usa sqlite3 de la biblioteca estándar de Python (sin ORM) para que el
código sea corto y fácil de explicar. Todas las consultas usan parámetros (?)
y nunca se arman con texto concatenado: así no hay inyección SQL.
"""
import json
import sqlite3
import time
from contextlib import contextmanager
from pathlib import Path
from typing import Iterator

ESQUEMA = """
CREATE TABLE IF NOT EXISTS usuarios (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    nombre        TEXT    NOT NULL,
    correo        TEXT    NOT NULL UNIQUE,      -- siempre en minúscula
    hash          TEXT    NOT NULL,             -- bcrypt, nunca la contraseña
    rol           TEXT    NOT NULL DEFAULT 'Empleado',
    estado        TEXT    NOT NULL DEFAULT 'pendiente',  -- pendiente | activa | desactivada
    campanas      TEXT    NOT NULL DEFAULT '[]',         -- lista JSON
    creado        INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS intentos (
    correo          TEXT    NOT NULL,
    ip              TEXT    NOT NULL,
    fallos          INTEGER NOT NULL DEFAULT 0,
    bloqueado_hasta INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (correo, ip)
);
CREATE TABLE IF NOT EXISTS auditoria (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    fecha   INTEGER NOT NULL,
    tipo    TEXT    NOT NULL,   -- registro, login_ok, login_fallo, bloqueo, ...
    correo  TEXT    NOT NULL DEFAULT '',
    ip      TEXT    NOT NULL DEFAULT '',
    detalle TEXT    NOT NULL DEFAULT ''
);
"""


class BaseDeDatos:
    """Acceso a SQLite. Cada operación abre su propia conexión (segura entre hilos)."""

    def __init__(self, ruta: Path) -> None:
        ruta.parent.mkdir(parents=True, exist_ok=True)
        self._ruta = ruta
        with self.conexion() as conexion:
            conexion.executescript(ESQUEMA)

    @contextmanager
    def conexion(self) -> Iterator[sqlite3.Connection]:
        """Abre una conexión; confirma (commit) si todo salió bien y la cierra siempre."""
        conexion = sqlite3.connect(self._ruta, timeout=10)
        conexion.row_factory = sqlite3.Row
        try:
            yield conexion
            conexion.commit()
        except Exception:
            conexion.rollback()
            raise
        finally:
            conexion.close()

    # ---------- usuarios ----------

    def crear_usuario(self, nombre: str, correo: str, hash_contrasena: str,
                      rol: str = "Empleado", estado: str = "pendiente") -> int:
        """Inserta un usuario. Lanza sqlite3.IntegrityError si el correo ya existe."""
        with self.conexion() as c:
            cursor = c.execute(
                "INSERT INTO usuarios (nombre, correo, hash, rol, estado, creado) VALUES (?,?,?,?,?,?)",
                (nombre, correo, hash_contrasena, rol, estado, int(time.time())),
            )
            return int(cursor.lastrowid)

    def usuario_por_correo(self, correo: str) -> sqlite3.Row | None:
        with self.conexion() as c:
            return c.execute("SELECT * FROM usuarios WHERE correo = ?", (correo,)).fetchone()

    def usuario_por_id(self, id_usuario: int) -> sqlite3.Row | None:
        with self.conexion() as c:
            return c.execute("SELECT * FROM usuarios WHERE id = ?", (id_usuario,)).fetchone()

    def listar_usuarios(self) -> list[sqlite3.Row]:
        with self.conexion() as c:
            return c.execute("SELECT * FROM usuarios ORDER BY id").fetchall()

    def actualizar_usuario(self, id_usuario: int, estado: str | None, rol: str | None,
                           campanas: list[str] | None) -> None:
        """Cambia solo los campos que llegan (los None se dejan como están)."""
        with self.conexion() as c:
            if estado is not None:
                c.execute("UPDATE usuarios SET estado = ? WHERE id = ?", (estado, id_usuario))
            if rol is not None:
                c.execute("UPDATE usuarios SET rol = ? WHERE id = ?", (rol, id_usuario))
            if campanas is not None:
                c.execute("UPDATE usuarios SET campanas = ? WHERE id = ?",
                          (json.dumps(campanas, ensure_ascii=False), id_usuario))

    # ---------- intentos de login (RF-SEC-06) ----------

    def estado_intentos(self, correo: str, ip: str) -> sqlite3.Row | None:
        with self.conexion() as c:
            return c.execute("SELECT * FROM intentos WHERE correo = ? AND ip = ?", (correo, ip)).fetchone()

    def guardar_intentos(self, correo: str, ip: str, fallos: int, bloqueado_hasta: int) -> None:
        with self.conexion() as c:
            c.execute(
                "INSERT INTO intentos (correo, ip, fallos, bloqueado_hasta) VALUES (?,?,?,?) "
                "ON CONFLICT(correo, ip) DO UPDATE SET fallos = excluded.fallos, "
                "bloqueado_hasta = excluded.bloqueado_hasta",
                (correo, ip, fallos, bloqueado_hasta),
            )

    def borrar_intentos(self, correo: str, ip: str | None = None) -> None:
        """Borra el contador de fallos (de una IP o de todas, si ip es None)."""
        with self.conexion() as c:
            if ip is None:
                c.execute("DELETE FROM intentos WHERE correo = ?", (correo,))
            else:
                c.execute("DELETE FROM intentos WHERE correo = ? AND ip = ?", (correo, ip))

    # ---------- auditoría ----------

    def auditar(self, tipo: str, correo: str = "", ip: str = "", detalle: str = "") -> None:
        """Anota un evento de seguridad. NUNCA recibe contraseñas ni tokens."""
        with self.conexion() as c:
            c.execute(
                "INSERT INTO auditoria (fecha, tipo, correo, ip, detalle) VALUES (?,?,?,?,?)",
                (int(time.time()), tipo, correo, ip, detalle),
            )

    def listar_auditoria(self, limite: int) -> list[sqlite3.Row]:
        with self.conexion() as c:
            return c.execute("SELECT * FROM auditoria ORDER BY id DESC LIMIT ?", (limite,)).fetchall()
