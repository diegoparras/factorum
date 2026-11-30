package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"testing"
)

func TestTipoSeguro(t *testing.T) {
	casos := map[string]string{
		"%PDF-1.4\n<html><script>alert(1)</script>": "application/pdf",
		"\n  %PDF-1.7":                    "application/pdf",
		"<html><script>alert(1)</script>": "application/octet-stream",
		"RIFF=1;\nWEBPVP8=1;alert(1)":     "image/webp", // disfrazado de WEBP: sale como imagen, nunca como script
		"\x89PNG\r\n\x1a\n":               "image/png",
		"\xff\xd8\xff\xe0":                "image/jpeg",
		"":                                "application/octet-stream",
	}
	for datos, quiero := range casos {
		if got := TipoSeguro([]byte(datos)); got != quiero {
			t.Errorf("TipoSeguro(%q) = %q, quiero %q", datos, got, quiero)
		}
	}
	// El tipo que declara quien sube no cuenta.
	if got := mimeDe(Archivo{Nombre: "f.pdf", Mime: "text/html", Datos: []byte("%PDF-1.4")}); got != "application/pdf" {
		t.Errorf("mimeDe usa el declarado: %q", got)
	}
}

// Muchos ZIP chicos que se expanden a mucho: el presupuesto es de todo el pedido.
func TestExpandirTieneUnPresupuestoPorPedido(t *testing.T) {
	const max = 1 << 20
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{0}, max-100)...)
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for i := range 6 {
		w, _ := zw.Create(fmt.Sprintf("f%d.pdf", i))
		_, _ = w.Write(pdf)
	}
	zw.Close()
	if zb.Len() > max {
		t.Fatalf("el ZIP de prueba tenía que quedar chico: %d", zb.Len())
	}
	var arch []Archivo
	for i := range 4 { // 24 archivos de casi 1 MB: tres veces el presupuesto (8 × 1 MB)
		arch = append(arch, Archivo{Nombre: fmt.Sprintf("z%d.zip", i), Datos: zb.Bytes()})
	}
	ok, desc := Expandir(arch, max)
	var total int
	for _, f := range ok {
		total += len(f.Datos)
	}
	if total > 8*max || len(ok) == 0 || len(desc) == 0 {
		t.Fatalf("expandió %d bytes en %d archivos, descartados %v", total, len(ok), desc)
	}
}
