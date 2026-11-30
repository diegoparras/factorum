package api_test

// Regresiones de la auditoría de seguridad de la 0.11.3, contra Postgres real (FACTORUM_TEST_DB).

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"
)

// Un «PDF» que es una página con un script, subido diciendo que es text/html: se guarda y se sirve
// como PDF (el tipo sale del contenido) y con una política que no deja ejecutar nada.
func TestElOriginalNoSeSirveConElTipoDeclarado(t *testing.T) {
	e := armar(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("cliente_cuit", cuitX)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="archivos"; filename="factura.pdf"`)
	h.Set("Content-Type", "text/html")
	fw, _ := mw.CreatePart(h)
	_, _ = fw.Write([]byte("%PDF-1.4\n<html><script>document.title='malo'</script></html>"))
	mw.Close()
	if st, m, _ := e.pedir(t, "POST", "/api/lotes", claveOp, &buf, mw.FormDataContentType()); st != 202 {
		t.Fatalf("lote: %d %v", st, m)
	}
	var doc int64
	var mime string
	if err := e.app.Store.Pool.QueryRow(context.Background(), `SELECT id, mime FROM documentos ORDER BY id DESC LIMIT 1`).Scan(&doc, &mime); err != nil {
		t.Fatal(err)
	}
	if mime != "application/pdf" {
		t.Errorf("el tipo guardado sale del contenido: %q", mime)
	}
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/documentos/%d/archivo", e.srv.URL, doc), nil)
	req.Header.Set("X-API-Key", claveLect)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if ct := res.Header.Get("Content-Type"); res.StatusCode != 200 || ct != "application/pdf" {
		t.Errorf("el original se sirve como PDF: %d %q", res.StatusCode, ct)
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") {
		t.Errorf("la API responde con una política cerrada: %q", csp)
	}
}

// Un admin con clientes asignados no ve ni cambia lo que es de toda la instalación: el mapa
// remitente → cliente, las personas y claves de otros clientes y la auditoría.
func TestAdminConClientesNoTocaLoDeTodos(t *testing.T) {
	e := armar(t)
	sup := e.crearSuperadmin(t)
	ana, _ := e.altaUsuario(t, sup, "ana@ejemplo.com", "admin", []string{cuitX})
	_, _ = e.altaUsuario(t, sup, "ye@ejemplo.com", "usuario", []string{cuitY})

	if st, m := sup.pedir("PUT", "/api/configuracion", map[string]any{"cambios": map[string]any{"clientes.canales": map[string]string{"facturas@clientey.com": cuitY}}}); st != 200 {
		t.Fatalf("el superadmin guarda el mapa: %d %v", st, m)
	}
	_, _, raw := ana.pedirCrudo("GET", "/api/configuracion", nil)
	if strings.Contains(string(raw), "clientey.com") {
		t.Errorf("ve remitentes de otro cliente: %s", raw)
	}
	if st, _ := ana.pedir("PUT", "/api/configuracion", map[string]any{"cambios": map[string]any{"clientes.canales": map[string]string{"facturas@clientey.com": cuitX}}}); st != 403 {
		t.Errorf("cambia el mapa de todos: %d", st)
	}
	if got := e.app.Config().CanalClienteCUIT["facturas@clientey.com"]; got != cuitY {
		t.Errorf("el mapa quedó en %q", got)
	}
	_, _, raw = ana.pedirCrudo("GET", "/api/usuarios", nil)
	if strings.Contains(string(raw), "ye@ejemplo.com") || !strings.Contains(string(raw), "ana@ejemplo.com") {
		t.Errorf("personas que ve: %s", raw)
	}
	if st, _ := ana.pedir("GET", "/api/auditoria", nil); st != 403 {
		t.Errorf("auditoría de toda la instalación: %d", st)
	}
	// Sin clientes asignados, un admin sigue viendo el mapa y la auditoría.
	lu, _ := e.altaUsuario(t, sup, "lu@ejemplo.com", "admin", nil)
	if _, _, raw := lu.pedirCrudo("GET", "/api/configuracion", nil); !strings.Contains(string(raw), "clientey.com") {
		t.Errorf("un admin de todos los clientes ve el mapa: %s", raw)
	}
	if st, _ := lu.pedir("GET", "/api/auditoria", nil); st != 200 {
		t.Errorf("auditoría para un admin de todos: %d", st)
	}
	// Entre pares no se restablece la contraseña (la temporal se le muestra a quien la pide).
	_, idOtro := e.altaUsuario(t, sup, "otro@ejemplo.com", "admin", nil)
	if st, _ := lu.pedir("POST", fmt.Sprintf("/api/usuarios/%d/restablecer", idOtro), nil); st != 403 {
		t.Errorf("un admin restablece a otro admin: %d", st)
	}
}

// Bajar el ZIP del Libro IVA deja el período presentado: con sesión pide la cabecera propia, que
// un link desde otro sitio no puede mandar.
func TestElZipDelLibroPideLaCabecera(t *testing.T) {
	e := armar(t)
	sup := e.crearSuperadmin(t)
	sup.sinCSRF = true
	if st, _ := sup.pedir("GET", "/api/libro-iva/archivos.zip?cliente="+cuitX+"&periodo=2026-11", nil); st != 403 {
		t.Errorf("sin X-Factorum: %d", st)
	}
	sup.sinCSRF = false
	if st, _ := sup.pedir("GET", "/api/libro-iva/archivos.zip?cliente="+cuitX+"&periodo=2026-11", nil); st == 403 {
		t.Errorf("con X-Factorum no se rechaza por la cabecera: %d", st)
	}
}

// Una clave guardada no se manda a un servidor distinto del que la recibió.
func TestLaClaveGuardadaNoVaAOtroServidor(t *testing.T) {
	e := armar(t)
	sup := e.crearSuperadmin(t)
	if st, m := sup.pedir("PUT", "/api/configuracion", map[string]any{"cambios": map[string]any{"smtp.host": "smtp.ejemplo.com", "smtp.usuario": "u", "smtp.clave": "una-clave-de-smtp", "smtp.remitente": "Factorum <f@ejemplo.com>"}}); st != 200 {
		t.Fatalf("guardar el SMTP: %d %v", st, m)
	}
	if st, _ := sup.pedir("PUT", "/api/configuracion", map[string]any{"cambios": map[string]any{"smtp.host": "smtp.otro.com"}}); st != 409 {
		t.Errorf("cambiar el servidor sin la clave: %d", st)
	}
	if _, m := sup.pedir("POST", "/api/configuracion/probar/correo_salida", map[string]any{"cambios": map[string]any{"smtp.host": "smtp.otro.com"}, "destino": "x@ejemplo.com"}); m["exito"] != false || !strings.Contains(fmt.Sprint(m["mensaje"]), "escribí de nuevo") {
		t.Errorf("probar contra otro servidor con la clave guardada: %v", m)
	}
	if st, m := sup.pedir("PUT", "/api/configuracion", map[string]any{"cambios": map[string]any{"smtp.host": "smtp.otro.com", "smtp.clave": "otra-clave-de-smtp"}}); st != 200 {
		t.Errorf("con la clave escrita de nuevo: %d %v", st, m)
	}
}
