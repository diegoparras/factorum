package almacen

import (
	"bytes"
	"testing"
)

// Lo sellado para un nombre no abre con otro: un secreto cifrado no se puede mover de lugar.
func TestSellarParaAtaElObjetoAlNombre(t *testing.T) {
	a, err := Nuevo(nil, bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	obj, err := a.SellarPara("ajuste:arcanum.api_key", []byte("ark_secreta"))
	if err != nil || !Atado(obj) {
		t.Fatalf("sellar: %v", err)
	}
	if b, err := a.AbrirPara("ajuste:arcanum.api_key", obj); err != nil || string(b) != "ark_secreta" {
		t.Fatalf("abre con su nombre: %q %v", b, err)
	}
	if _, err := a.AbrirPara("ajuste:ia.api_key", obj); err == nil {
		t.Fatal("no tiene que abrir con otro nombre")
	}
	if _, err := a.Abrir(obj); err == nil {
		t.Fatal("no tiene que abrir sin nombre")
	}
	// Lo de versiones anteriores (sin atar) se sigue leyendo.
	viejo, _ := a.Sellar([]byte("vieja"))
	if b, err := a.AbrirPara("ajuste:smtp.clave", viejo); err != nil || string(b) != "vieja" || Atado(viejo) {
		t.Fatalf("lo viejo se lee: %q %v", b, err)
	}
}
