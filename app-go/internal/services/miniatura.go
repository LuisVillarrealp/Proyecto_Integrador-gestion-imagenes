package services

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"sync"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// Miniaturas: una versión liviana de cada imagen para la galería.
//
// Por qué existen: sin ellas, mostrar 20 fotos en la galería obligaba al
// navegador a bajar 20 archivos de hasta 10 MB. La miniatura pesa unas
// decenas de KB, se genera una sola vez y se guarda en memoria.
//
// Solo usa la librería estándar (image, image/jpeg). El decodificador PNG ya
// se registra en imagenes.go.
const (
	// ladoMaximoMiniatura es el largo del lado mayor de la miniatura, en píxeles.
	ladoMaximoMiniatura = 480
	// calidadMiniatura es la calidad JPEG de la miniatura (1 a 100).
	calidadMiniatura = 78
	// pixelesMaximosParaMiniatura evita decodificar imágenes enormes: una
	// imagen de 36 millones de píxeles ocupa unos 150 MB al decodificarse.
	pixelesMaximosParaMiniatura = 36_000_000
	// miniaturasEnMemoria limita cuántas miniaturas se guardan (unos 30 KB cada una).
	miniaturasEnMemoria = 256
	// generacionesSimultaneas limita cuántas imágenes se decodifican a la vez,
	// para que una galería grande no dispare el uso de memoria.
	generacionesSimultaneas = 2
)

// almacenMiniaturas guarda las miniaturas ya generadas, protegido con un
// candado porque varias peticiones pueden llegar al mismo tiempo.
type almacenMiniaturas struct {
	candado     sync.Mutex
	porID       map[string][]byte
	turnoLibre  chan struct{} // semáforo: cada generación toma un lugar
	inicializar sync.Once
}

func (almacen *almacenMiniaturas) preparar() {
	almacen.inicializar.Do(func() {
		almacen.porID = make(map[string][]byte)
		almacen.turnoLibre = make(chan struct{}, generacionesSimultaneas)
	})
}

func (almacen *almacenMiniaturas) obtener(id string) ([]byte, bool) {
	almacen.preparar()
	almacen.candado.Lock()
	defer almacen.candado.Unlock()
	contenido, existe := almacen.porID[id]
	return contenido, existe
}

func (almacen *almacenMiniaturas) guardar(id string, contenido []byte) {
	almacen.preparar()
	almacen.candado.Lock()
	defer almacen.candado.Unlock()
	if len(almacen.porID) >= miniaturasEnMemoria {
		// Está llena: descarta una cualquiera (el mapa no tiene orden).
		for idViejo := range almacen.porID {
			delete(almacen.porID, idViejo)
			break
		}
	}
	almacen.porID[id] = contenido
}

func (almacen *almacenMiniaturas) olvidar(id string) {
	almacen.preparar()
	almacen.candado.Lock()
	defer almacen.candado.Unlock()
	delete(almacen.porID, id)
}

// Miniatura devuelve la imagen (metadatos) y su miniatura en JPEG.
// Aplica las mismas reglas de visibilidad que Descargar (403 si no le toca).
func (servicio *Imagenes) Miniatura(usuario models.Usuario, id string) (models.Imagen, []byte, error) {
	imagen, err := servicio.metadatos.Obtener(id)
	if err != nil {
		return models.Imagen{}, nil, err
	}
	if !puedeVer(usuario, imagen) {
		return models.Imagen{}, nil, models.ErrNoAutorizado
	}
	if contenido, existe := servicio.miniaturas.obtener(id); existe {
		return imagen, contenido, nil
	}

	// Toma un turno para decodificar (espera si ya hay dos en curso).
	servicio.miniaturas.turnoLibre <- struct{}{}
	defer func() { <-servicio.miniaturas.turnoLibre }()
	// Otra petición pudo generarla mientras esperábamos el turno.
	if contenido, existe := servicio.miniaturas.obtener(id); existe {
		return imagen, contenido, nil
	}

	archivoAbierto, err := servicio.archivos.Abrir(imagen.NombreArchivo())
	if err != nil {
		return models.Imagen{}, nil, err
	}
	defer archivoAbierto.Close()
	contenido, err := generarMiniatura(archivoAbierto)
	if err != nil {
		return models.Imagen{}, nil, err
	}
	servicio.miniaturas.guardar(id, contenido)
	return imagen, contenido, nil
}

// generarMiniatura lee una imagen JPG o PNG y devuelve su miniatura en JPEG.
func generarMiniatura(origen io.Reader) ([]byte, error) {
	// Se lee a memoria (máximo 10 MB + 1 para detectar excesos).
	datos, err := io.ReadAll(io.LimitReader(origen, models.TamanoMaximo+1))
	if err != nil {
		return nil, fmt.Errorf("leer imagen: %w", err)
	}
	// Primero solo la cabecera: si es gigante, no se decodifica.
	configuracion, _, err := image.DecodeConfig(bytes.NewReader(datos))
	if err != nil {
		return nil, fmt.Errorf("%w: no se puede leer la imagen", models.ErrDatosInvalidos)
	}
	if configuracion.Width <= 0 || configuracion.Height <= 0 ||
		configuracion.Width*configuracion.Height > pixelesMaximosParaMiniatura {
		return nil, fmt.Errorf("%w: imagen demasiado grande para generar miniatura", models.ErrDatosInvalidos)
	}
	imagenCompleta, _, err := image.Decode(bytes.NewReader(datos))
	if err != nil {
		return nil, fmt.Errorf("%w: no se puede decodificar la imagen", models.ErrDatosInvalidos)
	}
	reducida := reducir(imagenCompleta, ladoMaximoMiniatura)
	var salida bytes.Buffer
	if err := jpeg.Encode(&salida, reducida, &jpeg.Options{Quality: calidadMiniatura}); err != nil {
		return nil, fmt.Errorf("codificar miniatura: %w", err)
	}
	return salida.Bytes(), nil
}

// reducir escala la imagen para que su lado mayor mida ladoMaximo, promediando
// una muestra de píxeles de cada bloque (suficiente para una miniatura y mucho
// más rápido que promediar todos). Si la imagen tiene transparencia, se
// compone sobre fondo blanco porque JPEG no la admite.
func reducir(origen image.Image, ladoMaximo int) *image.RGBA {
	limites := origen.Bounds()
	ancho, alto := limites.Dx(), limites.Dy()
	nuevoAncho, nuevoAlto := ancho, alto
	if ancho >= alto && ancho > ladoMaximo {
		nuevoAncho = ladoMaximo
		nuevoAlto = max(1, alto*ladoMaximo/ancho)
	} else if alto > ancho && alto > ladoMaximo {
		nuevoAlto = ladoMaximo
		nuevoAncho = max(1, ancho*ladoMaximo/alto)
	}
	destino := image.NewRGBA(image.Rect(0, 0, nuevoAncho, nuevoAlto))
	const muestrasPorLado = 3
	for filaDestino := 0; filaDestino < nuevoAlto; filaDestino++ {
		desdeY := limites.Min.Y + filaDestino*alto/nuevoAlto
		hastaY := max(desdeY+1, limites.Min.Y+(filaDestino+1)*alto/nuevoAlto)
		pasoY := max(1, (hastaY-desdeY)/muestrasPorLado)
		for columnaDestino := 0; columnaDestino < nuevoAncho; columnaDestino++ {
			desdeX := limites.Min.X + columnaDestino*ancho/nuevoAncho
			hastaX := max(desdeX+1, limites.Min.X+(columnaDestino+1)*ancho/nuevoAncho)
			pasoX := max(1, (hastaX-desdeX)/muestrasPorLado)
			var sumaRojo, sumaVerde, sumaAzul, cantidad uint64
			for y := desdeY; y < hastaY; y += pasoY {
				for x := desdeX; x < hastaX; x += pasoX {
					rojo, verde, azul, opacidad := origen.At(x, y).RGBA()
					// Sobre fondo blanco: color + (blanco * transparencia restante).
					sumaRojo += uint64(rojo + (0xffff - opacidad))
					sumaVerde += uint64(verde + (0xffff - opacidad))
					sumaAzul += uint64(azul + (0xffff - opacidad))
					cantidad++
				}
			}
			destino.SetRGBA(columnaDestino, filaDestino, color.RGBA{
				R: uint8(sumaRojo / cantidad >> 8),
				G: uint8(sumaVerde / cantidad >> 8),
				B: uint8(sumaAzul / cantidad >> 8),
				A: 255,
			})
		}
	}
	return destino
}
