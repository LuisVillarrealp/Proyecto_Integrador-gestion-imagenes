package models

import (
	// crypto/rand: generador de números aleatorios SEGUROS (criptográficos).
	// Se usa rand.Read para llenar un arreglo de bytes con azar impredecible.
	// No se usa math/rand porque sus números se pueden adivinar.
	"crypto/rand"
	// encoding/hex: convierte bytes a texto hexadecimal (0-9 y a-f).
	// Se usa hex.EncodeToString para que los 16 bytes se vean como un
	// texto de 32 caracteres, por ejemplo "9f3a...".
	"encoding/hex"
)

// NuevoID genera un identificador único e impredecible de 128 bits en
// hexadecimal. Se usa como nombre del archivo en disco, así que nunca
// depende de lo que envíe el usuario.
//
// Por qué importa para la seguridad: si el nombre del archivo viniera del
// usuario, podría intentar sobrescribir otros archivos. Con un ID aleatorio
// eso es imposible, y además nadie puede adivinar el ID de otra imagen.
func NuevoID() (string, error) {
	// 16 bytes = 128 bits de azar.
	bytesAleatorios := make([]byte, 16)
	// Llena el arreglo con bytes aleatorios del sistema operativo.
	if _, err := rand.Read(bytesAleatorios); err != nil {
		return "", err
	}
	// Convierte los 16 bytes a un texto de 32 caracteres.
	return hex.EncodeToString(bytesAleatorios), nil
}
