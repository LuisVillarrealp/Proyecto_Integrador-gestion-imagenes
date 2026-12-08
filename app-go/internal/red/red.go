// Package red reúne utilidades de direcciones de red compartidas por el
// servidor y el cliente.
//
// Está en un paquete propio porque la usan los dos programas (cmd/server y
// internal/cliente) y así no se repite el código.
package red

import (
	// net: herramientas de red de bajo nivel. Aquí se usa net.SplitHostPort
	// (separar "host:puerto") y net.ParseIP (interpretar un texto como IP).
	"net"
	// strings: funciones para texto (TrimSpace, Trim, EqualFold).
	"strings"
)

// EsLoopback indica si direccion ("host:puerto" o "host") apunta SOLO a esta
// máquina. Una dirección sin host (":8443") escucha en todas las interfaces y
// por eso NO es loopback.
//
// Para qué sirve: es un candado de seguridad. Los modos inseguros de
// desarrollo (-sin-tls y -auth-dev) solo se permiten si esta función dice
// que la dirección es de la propia máquina, para que nadie los active por
// error en la red real.
func EsLoopback(direccion string) bool {
	direccion = strings.TrimSpace(direccion)
	host := direccion
	// Si viene "host:puerto", se queda solo con el host.
	if soloHost, _, err := net.SplitHostPort(direccion); err == nil {
		host = soloHost
	}
	// Las IPv6 vienen entre corchetes ([::1]); se los quita.
	host = strings.Trim(host, "[]")
	// Sin host (":8443") significa "todas las interfaces": NO es loopback.
	if host == "" {
		return false
	}
	// "localhost" siempre apunta a esta máquina.
	if strings.EqualFold(host, "localhost") {
		return true
	}
	// Para una IP numérica, el paquete net sabe si es de loopback
	// (127.0.0.1, ::1, etc.).
	direccionIP := net.ParseIP(host)
	return direccionIP != nil && direccionIP.IsLoopback()
}
