package models

import (
	// fmt: dar formato a textos. Aquí se usa fmt.Errorf con %w para crear
	// un error que "envuelve" a otro (ErrDatosInvalidos) y le suma contexto.
	"fmt"
	// slices: funciones para listas (slices). Aquí se usa slices.Clone para
	// entregar una COPIA de las campañas y que nadie modifique la original.
	"slices"
	// strings: funciones para texto. Aquí se usa TrimSpace (quitar espacios
	// sobrantes) y EqualFold (comparar sin distinguir mayúsculas).
	"strings"
)

// Rol determina qué operaciones puede hacer un usuario (matriz de permisos
// del documento de seguridad de la Fase 2).
//
// Es un tipo propio basado en string. Así el compilador distingue un Rol de
// cualquier otro texto y evita mezclarlos por error.
type Rol string

const (
	RolEmpleado      Rol = "Empleado"
	RolAdministrador Rol = "Administrador"
)

// Usuario es la identidad que entrega el servicio de autenticación.
// El servidor Go no guarda contraseñas: solo sabe quién es, su rol y sus
// campañas asignadas. Los campos son privados: una vez validada, la identidad
// no se puede alterar desde otro paquete.
//
// ENCAPSULAMIENTO: los campos empiezan con minúscula (id, nombre, rol...),
// por eso solo este paquete puede tocarlos. Los demás paquetes los leen con
// los métodos de acceso (ID(), Rol(), ...) y la única forma de crear un
// Usuario es NuevoUsuario, que valida los datos.
type Usuario struct {
	id       string
	nombre   string
	rol      Rol
	campanas []string // campañas asignadas (RF-SW-07)
}

// NuevoUsuario crea un Usuario con estado válido.
//
// "campanasAsignadas ...string" es un parámetro variádico: se pueden pasar
// cero, una o muchas campañas separadas por coma, y dentro de la función
// llegan como una lista.
func NuevoUsuario(id, nombre string, rol Rol, campanasAsignadas ...string) (Usuario, error) {
	// Quita espacios al inicio y al final.
	id = strings.TrimSpace(id)
	nombre = strings.TrimSpace(nombre)
	// Validación: id y nombre son obligatorios.
	if id == "" || nombre == "" {
		return Usuario{}, fmt.Errorf("%w: id y nombre son obligatorios", ErrDatosInvalidos)
	}
	// Validación: solo se aceptan los dos roles definidos.
	if rol != RolEmpleado && rol != RolAdministrador {
		return Usuario{}, fmt.Errorf("%w: rol desconocido %q", ErrDatosInvalidos, rol)
	}
	// Copia las campañas descartando las vacías.
	campanasLimpias := make([]string, 0, len(campanasAsignadas))
	for _, campana := range campanasAsignadas {
		if campana = strings.TrimSpace(campana); campana != "" {
			campanasLimpias = append(campanasLimpias, campana)
		}
	}
	return Usuario{id: id, nombre: nombre, rol: rol, campanas: campanasLimpias}, nil
}

// Métodos de acceso (solo lectura). Permiten LEER los campos privados sin
// permitir modificarlos.

func (usuario Usuario) ID() string            { return usuario.id }
func (usuario Usuario) Nombre() string        { return usuario.nombre }
func (usuario Usuario) Rol() Rol              { return usuario.rol }
func (usuario Usuario) Campanas() []string    { return slices.Clone(usuario.campanas) }
func (usuario Usuario) EsAdministrador() bool { return usuario.rol == RolAdministrador }

// TieneCampana indica si la campaña está asignada al usuario (sin distinguir
// mayúsculas). El Administrador no necesita asignación: se decide en el servicio.
//
// Es la comparación de fondo del "¿te toca?": recorre las campañas del
// usuario y devuelve true si alguna coincide.
func (usuario Usuario) TieneCampana(campana string) bool {
	campana = strings.TrimSpace(campana)
	for _, campanaAsignada := range usuario.campanas {
		// EqualFold ignora mayúsculas: "redes" y "Redes" son la misma.
		if strings.EqualFold(campanaAsignada, campana) {
			return true
		}
	}
	return false
}
