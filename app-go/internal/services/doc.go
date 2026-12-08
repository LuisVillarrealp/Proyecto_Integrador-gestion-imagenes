// Package services contiene la lógica de negocio del sistema de imágenes:
// validar lo que se sube, aplicar la matriz de permisos por rol y coordinar
// el almacenamiento de archivos y metadatos. No conoce HTTP.
//
// En el ejemplo del banco, esta es la "gerencia": decide si puedes hacer algo
// y si lo que traes es válido. No habla con la red (eso es handlers) ni toca
// el disco directamente (eso es storage).
package services
