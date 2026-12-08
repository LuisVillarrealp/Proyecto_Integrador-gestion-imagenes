package auth

import (
	"encoding/pem"
	"net/http/httptest"
)

// certificadoPEM devuelve el certificado del servidor de pruebas en formato PEM.
func certificadoPEM(servidor *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: servidor.Certificate().Raw})
}
