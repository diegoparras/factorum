package api

import (
	"net/http"
	"net/netip"
	"testing"
)

func TestIPClienteNoCreeLoQueEscribeElCliente(t *testing.T) {
	pedido := func(remoto string, xff ...string) *http.Request {
		r, _ := http.NewRequest("GET", "/", nil)
		r.RemoteAddr = remoto
		for _, x := range xff {
			r.Header.Add("X-Forwarded-For", x)
		}
		return r
	}
	// Sin lista: se le cree al proxy que conecta (IP privada) y solo lo último que anotó.
	if ip := ipCliente(nil, pedido("172.18.0.2:5000", "6.6.6.6, 190.1.2.3")); ip != "190.1.2.3" {
		t.Errorf("lo de la izquierda lo escribe el cliente: %q", ip)
	}
	if ip := ipCliente(nil, pedido("190.1.2.3:5000", "6.6.6.6")); ip != "190.1.2.3" {
		t.Errorf("sin proxy no se mira la cabecera: %q", ip)
	}
	if ip := ipCliente(nil, pedido("127.0.0.1:5000")); ip != "127.0.0.1" {
		t.Errorf("sin cabecera, la conexión: %q", ip)
	}
	// Con lista (Cloudflare adelante de Caddy): la última que no es un proxy.
	lista := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16"), netip.MustParsePrefix("173.245.48.0/20")}
	if ip := ipCliente(lista, pedido("172.18.0.2:5000", "6.6.6.6, 190.1.2.3, 173.245.48.9")); ip != "190.1.2.3" {
		t.Errorf("con lista de proxies: %q", ip)
	}
	if ip := ipCliente(lista, pedido("10.0.0.7:5000", "6.6.6.6")); ip != "10.0.0.7" {
		t.Errorf("una IP privada que no está en la lista no es un proxy: %q", ip)
	}
}
