// Este archivo (comandos.go) tiene UNA función por cada comando del cliente:
// cmdPing, cmdSubir, cmdListar, cmdDescargar, cmdActualizar y cmdEliminar.
// Cada una declara sus opciones, valida lo que escribió el usuario, le pide al
// paquete cliente que hable con el servidor y muestra el resultado.
package main

import (
	// bufio: lectura con buffer. Aquí se usa bufio.NewReader(...).ReadString
	// para leer la línea que escribe el usuario al confirmar un borrado.
	"bufio"
	// errors: errors.New (crear un error) y errors.Is (reconocer uno).
	"errors"
	// flag: opciones de cada comando (-archivo, -campana, -id, ...).
	"flag"
	// fmt: imprime textos (fmt.Fprintf, fmt.Fprintln) y crea errores (Errorf).
	"fmt"
	// io: io.Writer (pantalla), io.Reader (teclado) e io.Copy (copiar datos).
	"io"
	// os: manejo de archivos. Se usa os.OpenFile y las banderas (O_EXCL...) para
	// crear el archivo de descarga, y os.Remove para borrar uno a medias.
	"os"
	// path/filepath: se usa filepath.Base (nombre sin carpetas) y
	// filepath.Ext (extensión) para proponer un nombre.
	"path/filepath"
	"sort"
	// strings: funciones de texto (Split, TrimSpace, ToLower, Join).
	"strings"
	// text/tabwriter: alinea en columnas el texto de la tabla de "listar".
	"text/tabwriter"

	// cliente: paquete propio que habla con el servidor por la red.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/cliente"
	// models: paquete propio. Se usan MetaImagen, Imagen y Confidencialidad.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// nuevasOpciones crea el conjunto de opciones propio de un comando. Los
// mensajes de ayuda y error de flag salen por la pantalla de errores.
func nuevasOpciones(nombreComando string) *flag.FlagSet {
	opciones := flag.NewFlagSet(nombreComando, flag.ContinueOnError)
	opciones.SetOutput(os.Stderr)
	return opciones
}

// leerOpciones lee las opciones del comando y rechaza argumentos sueltos.
func leerOpciones(opciones *flag.FlagSet, argumentos []string) error {
	if err := opciones.Parse(argumentos); err != nil {
		return err
	}
	if opciones.NArg() > 0 {
		return fmt.Errorf("argumentos inesperados: %s", strings.Join(opciones.Args(), " "))
	}
	return nil
}

// tamanoLegible convierte bytes a "B", "KB" o "MB" según el tamaño.
func tamanoLegible(cantidadBytes int64) string {
	switch {
	case cantidadBytes >= 1<<20:
		return cliente.MegabytesLegibles(cantidadBytes)
	case cantidadBytes >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(cantidadBytes)/(1<<10))
	default:
		return fmt.Sprintf("%d B", cantidadBytes)
	}
}

// mostrarImagen imprime los datos de una imagen, uno por línea.
func mostrarImagen(salida io.Writer, imagen models.Imagen) {
	fmt.Fprintf(salida, "  ID:               %s\n", imagen.ID())
	fmt.Fprintf(salida, "  Nombre:           %s\n", imagen.Nombre())
	fmt.Fprintf(salida, "  Campaña:          %s\n", imagen.Campana())
	fmt.Fprintf(salida, "  Etiquetas:        %s\n", strings.Join(imagen.Etiquetas(), ", "))
	fmt.Fprintf(salida, "  Confidencialidad: %s\n", imagen.Confidencialidad())
	fmt.Fprintf(salida, "  Formato y tamaño: %s, %s\n", imagen.Formato(), tamanoLegible(imagen.Tamano()))
}

// cmdPing comprueba que el servidor responde (GET /salud). No necesita token.
func cmdPing(conexion *cliente.Cliente, direccion string, salida io.Writer) error {
	salud, err := conexion.Ping()
	if err != nil {
		return err
	}
	fmt.Fprintf(salida, "Servidor %s en %s (conexión verificada)\n", salud.Estado, direccion)
	return nil
}

// cmdSubir sube una imagen: POST /imagenes.
// Ejemplo: subir -archivo foto.png -campana "Camiseta 2026" -confidencialidad confidencial
func cmdSubir(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	// Cada opción devuelve un puntero al valor escrito (por eso se usa *nombre).
	opciones := nuevasOpciones("subir")
	rutaArchivo := opciones.String("archivo", "", "ruta de la imagen JPG o PNG [obligatorio]")
	nombre := opciones.String("nombre", "", "nombre de la imagen (por defecto, el del archivo sin extensión)")
	campana := opciones.String("campana", "", "campaña a la que pertenece [obligatorio]")
	etiquetas := opciones.String("etiquetas", "", "etiquetas separadas por coma")
	nivel := opciones.String("confidencialidad", "", "publica, interna o confidencial [obligatorio]")
	// Lee las opciones escritas y rechaza argumentos sueltos.
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *rutaArchivo == "" {
		return errors.New("falta -archivo con la ruta de la imagen")
	}
	// Si no se indicó nombre, usa el del archivo sin extensión.
	nombreImagen := *nombre
	if nombreImagen == "" {
		nombreDelArchivo := filepath.Base(*rutaArchivo)
		nombreImagen = strings.TrimSuffix(nombreDelArchivo, filepath.Ext(nombreDelArchivo))
	}

	// Le pide al paquete cliente que envíe el archivo con sus metadatos.
	// Etiquetas: el texto "a,b,c" se parte en la lista ["a","b","c"].
	imagen, err := conexion.Subir(*rutaArchivo, models.MetaImagen{
		Nombre:           nombreImagen,
		Campana:          *campana,
		Etiquetas:        strings.Split(*etiquetas, ","),
		Confidencialidad: models.Confidencialidad(*nivel),
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(salida, "Imagen subida correctamente")
	mostrarImagen(salida, imagen)
	return nil
}

// cmdListar lista las imágenes que el usuario puede ver: GET /imagenes.
// Los filtros son opcionales (campaña, etiqueta, nivel, fecha).
func cmdListar(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	opciones := nuevasOpciones("listar")
	var consulta cliente.Consulta
	// StringVar guarda el valor directamente en el campo indicado (&campo).
	opciones.StringVar(&consulta.Campana, "campana", "", "solo de esta campaña")
	opciones.StringVar(&consulta.Etiqueta, "etiqueta", "", "solo con esta etiqueta")
	opciones.StringVar(&consulta.Confidencialidad, "confidencialidad", "", "solo de este nivel (publica, interna o confidencial)")
	opciones.StringVar(&consulta.Desde, "desde", "", "solo desde esta fecha (AAAA-MM-DD)")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}

	imagenes, err := conexion.Listar(consulta)
	if err != nil {
		return err
	}
	if len(imagenes) == 0 {
		fmt.Fprintln(salida, "No hay imágenes que coincidan.")
		return nil
	}
	// tabwriter alinea las columnas separadas por tabulaciones (\t).
	tabla := tabwriter.NewWriter(salida, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tabla, "ID\tNOMBRE\tCAMPAÑA\tNIVEL\tFORMATO\tTAMAÑO\tAUTOR\tFECHA")
	for _, imagen := range imagenes {
		fmt.Fprintf(tabla, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			imagen.ID(), imagen.Nombre(), imagen.Campana(), imagen.Confidencialidad(), imagen.Formato(),
			tamanoLegible(imagen.Tamano()), imagen.Autor(), imagen.Fecha().Local().Format("2006-01-02 15:04"))
	}
	// Flush escribe la tabla ya alineada en la pantalla.
	if err := tabla.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(salida, "\n%d imagen(es)\n", len(imagenes))
	return nil
}

// cmdDescargar descarga una imagen a un archivo local: GET /imagenes/{id}.
func cmdDescargar(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	opciones := nuevasOpciones("descargar")
	id := opciones.String("id", "", "ID de la imagen [obligatorio]")
	rutaSalida := opciones.String("salida", "", "archivo de destino (por defecto, el nombre original en el directorio actual)")
	forzar := opciones.Bool("forzar", false, "sobrescribir si el archivo de destino ya existe")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *id == "" {
		return errors.New("falta -id con el identificador de la imagen")
	}

	// Pide el archivo; el cuerpo queda abierto para ir copiándolo por partes.
	descarga, err := conexion.Descargar(*id)
	if err != nil {
		return err
	}
	// defer: cierra la conexión al terminar la función.
	defer descarga.Cuerpo.Close()

	// Si no se indicó -salida, usa el nombre que propone el servidor.
	rutaDestino := *rutaSalida
	if rutaDestino == "" {
		rutaDestino = descarga.Nombre
	}
	// O_EXCL hace que falle si el archivo ya existe (para no pisarlo);
	// con -forzar se usa O_TRUNC, que lo vacía y lo reemplaza.
	modoApertura := os.O_WRONLY | os.O_CREATE | os.O_EXCL // no pisar archivos existentes
	if *forzar {
		modoApertura = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	archivoDestino, err := os.OpenFile(rutaDestino, modoApertura, 0o640)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s ya existe (use -forzar para sobrescribirlo o -salida para otro nombre)", rutaDestino)
	}
	if err != nil {
		return fmt.Errorf("crear %s: %w", rutaDestino, err)
	}

	// Copia lo recibido al archivo. Luego lo cierra y comprueba que llegó
	// completo (mismos bytes que anunció el servidor).
	bytesRecibidos, err := io.Copy(archivoDestino, descarga.Cuerpo)
	if errorAlCerrar := archivoDestino.Close(); err == nil {
		err = errorAlCerrar
	}
	if err == nil && descarga.Tamano >= 0 && bytesRecibidos != descarga.Tamano {
		err = fmt.Errorf("descarga incompleta: %d de %d bytes", bytesRecibidos, descarga.Tamano)
	}
	if err != nil {
		os.Remove(rutaDestino) // no dejar un archivo a medias
		return fmt.Errorf("guardar %s: %w", rutaDestino, err)
	}
	fmt.Fprintf(salida, "Imagen descargada en %s (%s)\n", rutaDestino, tamanoLegible(bytesRecibidos))
	return nil
}

// cmdActualizar cambia los metadatos de una imagen: PATCH /imagenes/{id}.
// Solo se cambian las opciones que el usuario escribió.
func cmdActualizar(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	opciones := nuevasOpciones("actualizar")
	id := opciones.String("id", "", "ID de la imagen [obligatorio]")
	nombre := opciones.String("nombre", "", "nuevo nombre")
	campana := opciones.String("campana", "", "nueva campaña")
	etiquetas := opciones.String("etiquetas", "", "nuevas etiquetas separadas por coma (reemplazan a las actuales)")
	nivel := opciones.String("confidencialidad", "", "nuevo nivel: publica, interna o confidencial")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *id == "" {
		return errors.New("falta -id con el identificador de la imagen")
	}
	// Visit recorre SOLO las opciones que el usuario escribió realmente
	// (distingue "no la puse" de "la puse vacía").
	camposIndicados := map[string]bool{}
	opciones.Visit(func(opcion *flag.Flag) { camposIndicados[opcion.Name] = true })
	if !camposIndicados["nombre"] && !camposIndicados["campana"] && !camposIndicados["etiquetas"] && !camposIndicados["confidencialidad"] {
		return errors.New("indique al menos un campo a cambiar: -nombre, -campana, -etiquetas o -confidencialidad")
	}

	// Se parte de los metadatos actuales y solo se cambia lo indicado.
	imagenActual, err := conexion.Buscar(*id)
	if err != nil {
		return err
	}
	// Meta() devuelve una copia editable; se modifica solo lo indicado.
	nuevaMeta := imagenActual.Meta()
	if camposIndicados["nombre"] {
		nuevaMeta.Nombre = *nombre
	}
	if camposIndicados["campana"] {
		nuevaMeta.Campana = *campana
	}
	if camposIndicados["etiquetas"] {
		nuevaMeta.Etiquetas = strings.Split(*etiquetas, ",")
	}
	if camposIndicados["confidencialidad"] {
		nuevaMeta.Confidencialidad = models.Confidencialidad(*nivel)
	}

	// Envía los metadatos nuevos; el servidor los valida y comprueba permisos.
	imagenActualizada, err := conexion.Actualizar(*id, nuevaMeta)
	if err != nil {
		return err
	}
	fmt.Fprintln(salida, "Imagen actualizada")
	mostrarImagen(salida, imagenActualizada)
	return nil
}

// cmdEliminar borra una imagen: DELETE /imagenes/{id}. Pide confirmación
// salvo que se use -si.
func cmdEliminar(conexion *cliente.Cliente, argumentos []string, entrada io.Reader, salida io.Writer) error {
	opciones := nuevasOpciones("eliminar")
	id := opciones.String("id", "", "ID de la imagen [obligatorio]")
	sinConfirmar := opciones.Bool("si", false, "no pedir confirmación")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *id == "" {
		return errors.New("falta -id con el identificador de la imagen")
	}

	// Pide confirmación leyendo una línea del teclado (entrada).
	if !*sinConfirmar {
		fmt.Fprintf(salida, "¿Eliminar la imagen %s? Esta acción no se puede deshacer [s/N]: ", *id)
		lineaLeida, _ := bufio.NewReader(entrada).ReadString('\n')
		confirmacion := strings.ToLower(strings.TrimSpace(lineaLeida))
		if confirmacion != "s" && confirmacion != "si" && confirmacion != "sí" {
			fmt.Fprintln(salida, "Operación cancelada.")
			return nil
		}
	}
	// Pide al servidor que borre la imagen.
	if err := conexion.Eliminar(*id); err != nil {
		return err
	}
	fmt.Fprintf(salida, "Imagen %s eliminada\n", *id)
	return nil
}

// ---------- Cuenta y administración (integración con FastAPI) ----------

// leerContrasena obtiene la contraseña SIN pasarla como argumento (quedaría en el
// historial de la terminal): primero la variable PI_CONTRASENA y, si no existe,
// una línea de la entrada estándar.
func leerContrasena(entrada io.Reader, salida io.Writer) (string, error) {
	if valor := os.Getenv("PI_CONTRASENA"); valor != "" {
		return valor, nil
	}
	fmt.Fprint(salida, "Contraseña (se leerá una línea, tenga cuidado de que no se vea): ")
	linea, err := bufio.NewReader(entrada).ReadString('\n')
	if err != nil && linea == "" {
		return "", errors.New("no se recibió la contraseña (use la variable PI_CONTRASENA o escríbala y presione Enter)")
	}
	return strings.TrimRight(linea, "\r\n"), nil
}

func cmdRegistro(conexion *cliente.Cliente, argumentos []string, entrada io.Reader, salida io.Writer) error {
	opciones := nuevasOpciones("registro")
	nombre := opciones.String("nombre", "", "nombre completo [obligatorio]")
	correo := opciones.String("correo", "", "correo electrónico [obligatorio]")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *nombre == "" || *correo == "" {
		return errors.New("faltan -nombre y -correo")
	}
	contrasena, err := leerContrasena(entrada, salida)
	if err != nil {
		return err
	}
	usuario, err := conexion.Registrar(*nombre, *correo, contrasena)
	if err != nil {
		return err
	}
	fmt.Fprintf(salida, "Cuenta creada para %s (estado: %s). Un Administrador debe activarla antes de que pueda iniciar sesión.\n", usuario.Correo, usuario.Estado)
	return nil
}

func cmdLogin(conexion *cliente.Cliente, argumentos []string, entrada io.Reader, salida io.Writer) error {
	opciones := nuevasOpciones("login")
	correo := opciones.String("correo", "", "correo electrónico [obligatorio]")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *correo == "" {
		return errors.New("falta -correo")
	}
	contrasena, err := leerContrasena(entrada, salida)
	if err != nil {
		return err
	}
	sesion, err := conexion.IniciarSesion(*correo, contrasena)
	if err != nil {
		return err
	}
	fmt.Fprintf(salida, "Sesión iniciada. El token vence en %d minutos.\n", sesion.ExpiraEn/60)
	fmt.Fprintf(salida, "Para usarlo:  export PI_TOKEN=%s\n", sesion.Token)
	return nil
}

func cmdUsuarios(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	if err := leerOpciones(nuevasOpciones("usuarios"), argumentos); err != nil {
		return err
	}
	usuarios, err := conexion.Usuarios()
	if err != nil {
		return err
	}
	tabla := tabwriter.NewWriter(salida, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tabla, "ID\tNOMBRE\tCORREO\tROL\tESTADO\tCAMPAÑAS")
	for _, usuario := range usuarios {
		fmt.Fprintf(tabla, "%d\t%s\t%s\t%s\t%s\t%s\n", usuario.ID, usuario.Nombre, usuario.Correo,
			usuario.Rol, usuario.Estado, strings.Join(usuario.Campanas, ", "))
	}
	return tabla.Flush()
}

func cmdGestionar(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	opciones := nuevasOpciones("gestionar")
	id := opciones.Int("id", 0, "ID del usuario [obligatorio]")
	estado := opciones.String("estado", "", "pendiente, activa o desactivada")
	rol := opciones.String("rol", "", "Empleado o Administrador")
	campanas := opciones.String("campanas", "", "campañas separadas por coma (reemplaza la lista)")
	sinCampanas := opciones.Bool("sin-campanas", false, "quita todas las campañas asignadas")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *id <= 0 {
		return errors.New("falta -id con el ID del usuario (véalo con el comando «usuarios»)")
	}
	var cambios cliente.CambiosUsuario
	if *estado != "" {
		cambios.Estado = estado
	}
	if *rol != "" {
		cambios.Rol = rol
	}
	switch {
	case *sinCampanas:
		vacia := []string{}
		cambios.Campanas = &vacia
	case *campanas != "":
		lista := strings.Split(*campanas, ",")
		cambios.Campanas = &lista
	}
	if cambios.Estado == nil && cambios.Rol == nil && cambios.Campanas == nil {
		return errors.New("indique al menos un cambio: -estado, -rol, -campanas o -sin-campanas")
	}
	usuario, err := conexion.GestionarUsuario(*id, cambios)
	if err != nil {
		return err
	}
	fmt.Fprintf(salida, "Usuario %d actualizado: %s, %s, campañas: [%s]\n", usuario.ID, usuario.Rol, usuario.Estado, strings.Join(usuario.Campanas, ", "))
	return nil
}

func cmdDesbloquear(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	opciones := nuevasOpciones("desbloquear")
	id := opciones.Int("id", 0, "ID del usuario [obligatorio]")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	if *id <= 0 {
		return errors.New("falta -id con el ID del usuario")
	}
	if err := conexion.Desbloquear(*id); err != nil {
		return err
	}
	fmt.Fprintf(salida, "Usuario %d desbloqueado.\n", *id)
	return nil
}

// mostrarConteos imprime un mapa ordenado de mayor a menor cantidad.
func mostrarConteos(salida io.Writer, titulo string, conteos map[string]int) {
	if len(conteos) == 0 {
		return
	}
	claves := make([]string, 0, len(conteos))
	for clave := range conteos {
		claves = append(claves, clave)
	}
	sort.Slice(claves, func(i, j int) bool {
		if conteos[claves[i]] != conteos[claves[j]] {
			return conteos[claves[i]] > conteos[claves[j]]
		}
		return claves[i] < claves[j]
	})
	fmt.Fprintf(salida, "\n%s:\n", titulo)
	for _, clave := range claves {
		fmt.Fprintf(salida, "  %-24s %d\n", clave, conteos[clave])
	}
}

func cmdEstadisticas(conexion *cliente.Cliente, argumentos []string, salida io.Writer) error {
	opciones := nuevasOpciones("estadisticas")
	desde := opciones.String("desde", "", "solo eventos desde esta fecha (AAAA-MM-DD)")
	if err := leerOpciones(opciones, argumentos); err != nil {
		return err
	}
	resumen, err := conexion.Estadisticas(*desde)
	if err != nil {
		return err
	}
	fmt.Fprintf(salida, "Eventos registrados: %d (denegados: %d)\n", resumen.TotalEventos, resumen.IntentosDenegados)
	fmt.Fprintf(salida, "Volumen subido: %s | descargado: %s\n", tamanoLegible(resumen.BytesSubidos), tamanoLegible(resumen.BytesBajados))
	mostrarConteos(salida, "Por operación", resumen.PorOperacion)
	mostrarConteos(salida, "Por resultado", resumen.PorResultado)
	mostrarConteos(salida, "Por sede", resumen.PorSede)
	mostrarConteos(salida, "Por campaña", resumen.PorCampana)
	mostrarConteos(salida, "Por usuario", resumen.PorUsuario)
	for _, operacion := range []string{"subir", "descargar"} {
		if tiempos, hay := resumen.Tiempos[operacion]; hay {
			fmt.Fprintf(salida, "\nTiempos de %s (%d ok): media %.1f ms, p95 %.1f ms, máx %.1f ms\n",
				operacion, tiempos.Cantidad, tiempos.DuracionMediaMs, tiempos.DuracionP95Ms, tiempos.DuracionMaxMs)
		}
	}
	return nil
}
