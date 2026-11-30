package pdfx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"testing"
)

// Un PNG de pocos bytes que declara 40000×40000: no se decodifica (pediría más de 1 GB).
func TestDecodificarFrenaLasImagenesEnormes(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 40000)
	binary.BigEndian.PutUint32(ihdr[4:], 40000)
	ihdr[8], ihdr[9] = 8, 0 // 8 bits, escala de grises
	_ = binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	trozo := append([]byte("IHDR"), ihdr...)
	b.Write(trozo)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(trozo))
	if _, err := Decodificar(&b); !errors.Is(err, ErrImagenEnorme) {
		t.Fatalf("esperaba ErrImagenEnorme, salió %v", err)
	}

	var chica bytes.Buffer
	_ = png.Encode(&chica, image.NewGray(image.Rect(0, 0, 20, 10)))
	img, err := Decodificar(&chica)
	if err != nil || img.Bounds().Dx() != 20 || img.Bounds().Dy() != 10 {
		t.Fatalf("una imagen normal se lee entera: %v %v", img, err)
	}
}
