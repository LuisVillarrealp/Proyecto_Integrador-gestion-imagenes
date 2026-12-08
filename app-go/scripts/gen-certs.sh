#!/usr/bin/env bash
# Genera una CA propia del proyecto y un certificado de servidor firmado por ella.
# Uso: scripts/gen-certs.sh [directorio] [IP o nombre del servidor]...
# Ejemplo: scripts/gen-certs.sh certs 10.10.0.50
# Resultado en el directorio: ca.pem (se distribuye a clientes/navegadores),
# ca.key (SE GUARDA APARTE, nunca en el repositorio), servidor.pem y servidor.key.
# Qué es una CA: una "autoridad certificadora" es quien firma los certificados.
# El servidor muestra su certificado para probar quién es, y el cliente solo le
# cree si lo firmó una CA en la que confía (se la indicamos con -ca ca.pem).
#
# set -e: el script se detiene si un comando falla.
# set -u: error si se usa una variable que no existe.
# set -o pipefail: falla si falla cualquier parte de una tubería (a | b).
set -euo pipefail

# Git Bash (Windows) convierte "/O=..." en una ruta de archivo; esto lo evita.
export MSYS_NO_PATHCONV=1
export MSYS2_ARG_CONV_EXCL="*"

# Primer argumento: carpeta de salida (por defecto "certs"). Los demás son los
# nombres o IPs con los que los clientes llegarán al servidor.
DIR="${1:-certs}"
shift || true
HOSTS=("$@")
# Si no se indicó ninguno, usa localhost y 127.0.0.1.
[ ${#HOSTS[@]} -eq 0 ] && HOSTS=("localhost" "127.0.0.1")

mkdir -p "$DIR"
# umask 077: los archivos se crean legibles solo por su dueño (las llaves
# privadas no deben ser legibles por otros).
umask 077

# Autoridad certificadora (EC P-256, 1 año)
# 1) genera la llave privada de la CA; 2) crea el certificado de la CA
# auto-firmado (x509 -new). CA:TRUE indica que este certificado puede firmar otros.
openssl ecparam -name prime256v1 -genkey -noout -out "$DIR/ca.key"
openssl req -x509 -new -key "$DIR/ca.key" -sha256 -days 365 \
  -subj "/O=Proyecto Integrador UIDE/CN=CA Proyecto Integrador" \
  -addext "basicConstraints=critical,CA:TRUE,pathlen:0" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -out "$DIR/ca.pem"

# Los navegadores y Go validan el SAN (no el CN): se listan todos los destinos.
# SAN = "Subject Alternative Name": la lista de IPs y nombres válidos del
# servidor. Si el cliente se conecta a una dirección que no está aquí, rechaza
# el certificado.
SAN=""
for h in "${HOSTS[@]}"; do
  if [[ "$h" =~ ^[0-9.]+$ || "$h" == *:* ]]; then SAN+="IP:$h,"; else SAN+="DNS:$h,"; fi
done
SAN="${SAN%,}"

# Llave privada del servidor y su solicitud de certificado (CSR).
openssl ecparam -name prime256v1 -genkey -noout -out "$DIR/servidor.key"
openssl req -new -key "$DIR/servidor.key" -subj "/O=Proyecto Integrador UIDE/CN=${HOSTS[0]}" -out "$DIR/servidor.csr"
# Archivo de extensiones real (no <(...)): openssl.exe de Windows no lee tuberías de Bash.
printf "subjectAltName=%s\nbasicConstraints=CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\n" "$SAN" > "$DIR/extensiones.cnf"
# La CA firma la solicitud: así nace servidor.pem (válido 180 días).
openssl x509 -req -in "$DIR/servidor.csr" -CA "$DIR/ca.pem" -CAkey "$DIR/ca.key" -CAcreateserial \
  -sha256 -days 180 -extfile "$DIR/extensiones.cnf" -out "$DIR/servidor.pem"
# Borra los archivos temporales que ya no se necesitan.
rm -f "$DIR/servidor.csr" "$DIR/ca.srl" "$DIR/extensiones.cnf"
# Las llaves privadas quedan legibles solo por su dueño.
chmod 600 "$DIR"/*.key 2>/dev/null || true
echo "Listo en $DIR/ (SAN: $SAN). Instale ca.pem como autoridad de confianza en los equipos cliente."
