package services

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// pngGrande crea un PNG de 1600x900 con una franja roja a la izquierda y
// el resto azul, y una zona transparente arriba a la derecha.
func pngGrande(t *testing.T) []byte {
	t.Helper()
	lienzo := image.NewNRGBA(image.Rect(0, 0, 1600, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 1600; x++ {
			switch {
			case x < 400:
				lienzo.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			case y < 200 && x > 1200:
				lienzo.SetNRGBA(x, y, color.NRGBA{}) // transparente
			default:
				lienzo.SetNRGBA(x, y, color.NRGBA{B: 255, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, lienzo); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMiniaturaEsLivianaYConservaProporcion(t *testing.T) {
	s, _ := nuevoServicio(t)
	original := pngGrande(t)
	img, err := s.Subir(autor, metaDe(models.Confidencial), bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	_, miniatura, err := s.Miniatura(autor, img.ID())
	if err != nil {
		t.Fatal(err)
	}
	decodificada, err := jpeg.Decode(bytes.NewReader(miniatura))
	if err != nil {
		t.Fatalf("la miniatura no es un JPEG válido: %v", err)
	}
	limites := decodificada.Bounds()
	if limites.Dx() != 480 || limites.Dy() != 270 {
		t.Errorf("tamaño = %dx%d, esperaba 480x270", limites.Dx(), limites.Dy())
	}
	if len(miniatura) >= len(original) {
		t.Errorf("la miniatura (%d B) no es más liviana que el original (%d B)", len(miniatura), len(original))
	}
	// Franja izquierda roja, centro azul, zona transparente = blanca.
	casos := []struct {
		x, y int
		rojo bool
		azul bool
		blan bool
	}{{20, 100, true, false, false}, {240, 150, false, true, false}, {470, 10, false, false, true}}
	for _, c := range casos {
		r, g, b, _ := decodificada.At(c.x, c.y).RGBA()
		r, g, b = r>>8, g>>8, b>>8
		switch {
		case c.rojo && !(r > 200 && g < 60 && b < 60):
			t.Errorf("(%d,%d) debía ser rojo y es %d,%d,%d", c.x, c.y, r, g, b)
		case c.azul && !(b > 200 && r < 60 && g < 60):
			t.Errorf("(%d,%d) debía ser azul y es %d,%d,%d", c.x, c.y, r, g, b)
		case c.blan && !(r > 220 && g > 220 && b > 220):
			t.Errorf("(%d,%d) debía ser blanco (transparente) y es %d,%d,%d", c.x, c.y, r, g, b)
		}
	}
}

func TestMiniaturaDeImagenPequenaNoSeAmplia(t *testing.T) {
	s, _ := nuevoServicio(t)
	img, err := s.Subir(autor, metaDe(models.Interna), bytes.NewReader(pngValido(t)))
	if err != nil {
		t.Fatal(err)
	}
	_, miniatura, err := s.Miniatura(autor, img.ID())
	if err != nil {
		t.Fatal(err)
	}
	decodificada, err := jpeg.Decode(bytes.NewReader(miniatura))
	if err != nil {
		t.Fatal(err)
	}
	if decodificada.Bounds().Dx() != 8 || decodificada.Bounds().Dy() != 8 {
		t.Errorf("una imagen de 8x8 no debe ampliarse: %v", decodificada.Bounds())
	}
}

func TestMiniaturaRespetaPermisosYExistencia(t *testing.T) {
	s, _ := nuevoServicio(t)
	img, err := s.Subir(autor, metaDe(models.Confidencial), bytes.NewReader(pngValido(t)))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Miniatura(otroEmpl, img.ID()); !errors.Is(err, models.ErrNoAutorizado) {
		t.Errorf("otra campaña: err = %v, esperaba ErrNoAutorizado", err)
	}
	if _, _, err := s.Miniatura(admin, "no-existe"); !errors.Is(err, models.ErrNoEncontrado) {
		t.Errorf("id inexistente: err = %v, esperaba ErrNoEncontrado", err)
	}
	if _, miniatura, err := s.Miniatura(admin, img.ID()); err != nil || len(miniatura) == 0 {
		t.Errorf("el administrador debe poder verla: %v", err)
	}
}

func TestMiniaturaSeOlvidaAlEliminar(t *testing.T) {
	s, _ := nuevoServicio(t)
	img, err := s.Subir(autor, metaDe(models.Interna), bytes.NewReader(pngValido(t)))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Miniatura(autor, img.ID()); err != nil {
		t.Fatal(err)
	}
	if err := s.Eliminar(autor, img.ID()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Miniatura(autor, img.ID()); !errors.Is(err, models.ErrNoEncontrado) {
		t.Errorf("tras eliminar: err = %v, esperaba ErrNoEncontrado", err)
	}
	if _, existe := s.miniaturas.obtener(img.ID()); existe {
		t.Error("la miniatura debía borrarse de la memoria")
	}
}

func TestGenerarMiniaturaRechazaBasuraYGigantes(t *testing.T) {
	if _, err := generarMiniatura(bytes.NewReader([]byte("no soy una imagen"))); !errors.Is(err, models.ErrDatosInvalidos) {
		t.Errorf("basura: err = %v", err)
	}
	// Un PNG de 7000x6000 (42 MP) pasa la subida (pesa poco) pero no debe decodificarse.
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 7000, 6000))); err != nil {
		t.Fatal(err)
	}
	if _, err := generarMiniatura(&buf); !errors.Is(err, models.ErrDatosInvalidos) {
		t.Errorf("gigante: err = %v, esperaba ErrDatosInvalidos", err)
	}
}
