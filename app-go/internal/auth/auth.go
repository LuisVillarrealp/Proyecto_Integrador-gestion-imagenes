// Package auth define cómo el servidor Go identifica al usuario de cada petición.
//
// El servidor NO implementa autenticación propia: eso es responsabilidad del
// servicio FastAPI. Aquí solo se define la interfaz que el resto del código
// usa. En este prototipo la implementa Dev (tokens de prueba); en las semanas
// 11-12 se agregará una implementación que valide el JWT emitido por FastAPI,
// sin tocar el resto del código.
//
// En el ejemplo del banco, es la "verificación de credencial": responde la
// pregunta "¿quién eres?".
package auth

import (
	// encoding/json: se usa json.Unmarshal para convertir el texto del
	// archivo usuarios_dev.json en datos de Go.
	"encoding/json"
	// fmt: se usa fmt.Errorf (con %w) para crear errores con contexto.
	"fmt"
	// os: acceso al sistema operativo. Aquí se usa os.ReadFile para leer
	// el archivo de usuarios de prueba.
	"os"
	// strings: funciones de texto. Se usa Cut (partir un texto en dos),
	// TrimSpace (quitar espacios) y EqualFold (comparar sin mayúsculas).
	"strings"

	// models: paquete propio con Usuario, Rol y ErrNoAutenticado.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// Autenticador convierte un token en el usuario que representa.
// Devuelve models.ErrNoAutenticado si el token no es válido.
//
// Es una INTERFAZ: describe QUÉ debe poder hacer un autenticador (Validar),
// sin decir CÓMO. Hoy lo implementa Dev (tokens de prueba) y más adelante
// otra versión que lea el JWT de FastAPI. El resto del código solo conoce la
// interfaz, por eso el cambio no lo afecta.
type Autenticador interface {
	Validar(token string) (models.Usuario, error)
}

// TokenDeCabecera extrae el token de una cabecera "Authorization: Bearer <token>".
func TokenDeCabecera(cabecera string) (string, error) {
	// Cut parte el texto en dos en el primer espacio: "Bearer" y el token.
	esquema, token, separado := strings.Cut(strings.TrimSpace(cabecera), " ")
	token = strings.TrimSpace(token)
	// Debe haber espacio, el esquema debe ser "Bearer" y el token no estar vacío.
	if !separado || !strings.EqualFold(esquema, "Bearer") || token == "" {
		return "", models.ErrNoAutenticado
	}
	return token, nil
}

// Dev es un Autenticador SOLO PARA DESARROLLO: busca el token en una tabla
// cargada desde un JSON con tokens ficticios. No verifica firmas ni expiración,
// por eso el servidor solo lo acepta escuchando en loopback (ver cmd/server).
// En la integración (semanas 11-12) se reemplaza por la validación del JWT de
// FastAPI, sin cambiar el resto del código.
type Dev struct {
	// Tabla (map) que relaciona cada token con su usuario.
	usuariosPorToken map[string]models.Usuario
}

// Comprobación en tiempo de compilación: si Dev dejara de cumplir la
// interfaz Autenticador, el programa no compilaría.
var _ Autenticador = (*Dev)(nil)

// usuarioDevJSON es la forma de cada usuario de prueba en el archivo JSON.
//
// Los campos van con mayúscula para que encoding/json pueda llenarlos, y las
// etiquetas (`json:"id"`) dicen cómo se llaman en el archivo. Es una
// estructura intermedia: models.Usuario tiene campos privados y json no
// puede llenarlos, así que primero se lee aquí y luego se pasa por
// models.NuevoUsuario, que valida.
type usuarioDevJSON struct {
	ID       string     `json:"id"`
	Nombre   string     `json:"nombre"`
	Rol      models.Rol `json:"rol"`
	Campanas []string   `json:"campanas"`
}

// NuevoDev carga la tabla de tokens de prueba desde un archivo JSON con la
// forma {"token": {"id": "...", "nombre": "...", "rol": "...", "campanas": [...]}}.
// Cada usuario pasa por models.NuevoUsuario, así que se valida al cargar.
func NuevoDev(rutaArchivo string) (*Dev, error) {
	// Lee todo el archivo a memoria.
	contenido, err := os.ReadFile(rutaArchivo)
	if err != nil {
		return nil, fmt.Errorf("leer usuarios de prueba: %w", err)
	}
	// Convierte el JSON en un map: token -> datos del usuario.
	var usuariosLeidos map[string]usuarioDevJSON
	if err := json.Unmarshal(contenido, &usuariosLeidos); err != nil {
		return nil, fmt.Errorf("usuarios de prueba inválidos en %s: %w", rutaArchivo, err)
	}
	autenticadorDev := &Dev{usuariosPorToken: make(map[string]models.Usuario, len(usuariosLeidos))}
	for token, leido := range usuariosLeidos {
		// NuevoUsuario valida id, nombre y rol; "..." expande la lista de campañas.
		usuarioValido, err := models.NuevoUsuario(leido.ID, leido.Nombre, leido.Rol, leido.Campanas...)
		if err != nil {
			return nil, fmt.Errorf("usuario de prueba %q: %w", leido.ID, err)
		}
		autenticadorDev.usuariosPorToken[token] = usuarioValido
	}
	return autenticadorDev, nil
}

// Validar devuelve el usuario asociado al token de prueba.
func (autenticadorDev *Dev) Validar(token string) (models.Usuario, error) {
	// En un map, la segunda variable (existe) indica si la clave estaba.
	usuario, existe := autenticadorDev.usuariosPorToken[token]
	if !existe {
		return models.Usuario{}, models.ErrNoAutenticado
	}
	return usuario, nil
}
