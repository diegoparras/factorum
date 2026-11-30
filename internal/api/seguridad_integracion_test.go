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

	"github.com/diegoparras/factorum/internal/app"
	"github.com/diegoparras/factorum/internal/config"
	"github.com/diegoparras/factorum/internal/correo"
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

// La cuenta queda atada a la identidad de Lockatus que entró primero: otra identidad con el mismo
// email no entra hasta que un admin suelte el vínculo.
func TestLockatusAtaLaCuentaALaIdentidad(t *testing.T) {
	e := armarLockatus(t, nil)
	sup := e.crearSuperadmin(t)
	if fin, _ := e.entrarLK(t, e.nav(t), persona("ana@cliente.com", "role", "usuario")); fin != "/" {
		t.Fatalf("primera entrada: %q", fin)
	}
	if fin, _ := e.entrarLK(t, e.nav(t), persona("ana@cliente.com", "role", "usuario")); fin != "/" {
		t.Fatalf("la misma identidad vuelve a entrar: %q", fin)
	}
	otra := persona("ana@cliente.com", "role", "usuario", "sub", "otra-persona-con-ese-email")
	if fin, _ := e.entrarLK(t, e.nav(t), otra); fin != "/?lockatus=otra_identidad" {
		t.Fatalf("otra identidad con el mismo email: %q", fin)
	}
	var id int64
	_ = e.app.Store.Pool.QueryRow(context.Background(), `SELECT id FROM usuarios WHERE email='ana@cliente.com'`).Scan(&id)
	_, _, raw := sup.pedirCrudo("GET", "/api/usuarios", nil)
	if !strings.Contains(string(raw), `"lockatus_vinculado":true`) {
		t.Errorf("la lista dice quién está atado: %s", raw)
	}
	if st, m := sup.pedir("PATCH", fmt.Sprintf("/api/usuarios/%d", id), map[string]any{"desvincular_lockatus": true}); st != 200 {
		t.Fatalf("soltar el vínculo: %d %v", st, m)
	}
	if fin, _ := e.entrarLK(t, e.nav(t), otra); fin != "/" {
		t.Fatalf("con el vínculo suelto entra y queda atada: %q", fin)
	}
	if fin, _ := e.entrarLK(t, e.nav(t), persona("ana@cliente.com", "role", "usuario")); fin != "/?lockatus=otra_identidad" {
		t.Fatalf("la anterior ya no entra: %q", fin)
	}
}

// Una contraseña temporal que quedó sin usar vence.
func TestLaClaveTemporalVence(t *testing.T) {
	e := armar(t)
	sup := e.crearSuperadmin(t)
	_, m := sup.pedir("POST", "/api/usuarios", map[string]any{"email": "nuevo@ejemplo.com", "nombre": "Nuevo", "rol": "usuario"})
	temp, _ := m["clave_temporal"].(string)
	if temp == "" {
		t.Fatalf("alta: %v", m)
	}
	if st, _ := e.navegador(t).pedir("POST", "/api/sesion", map[string]string{"email": "nuevo@ejemplo.com", "clave": temp}); st != 200 {
		t.Fatalf("recién creada entra: %d", st)
	}
	_, _ = e.app.Store.Pool.Exec(context.Background(), `UPDATE usuarios SET clave_desde = now() - interval '8 days' WHERE email='nuevo@ejemplo.com'`)
	if st, m := e.navegador(t).pedir("POST", "/api/sesion", map[string]string{"email": "nuevo@ejemplo.com", "clave": temp}); st != 403 || !strings.Contains(fmt.Sprint(m["error"]), "venció") {
		t.Fatalf("temporal vieja: %d %v", st, m)
	}
}

// Fallar a propósito con el email de otro, desde otra IP, no lo deja afuera en la IP desde la que
// siempre entra.
func TestElBloqueoPorEmailNoDejaAfueraAlDuenio(t *testing.T) {
	e := armar(t)
	e.crearSuperadmin(t)
	casa := e.navegador(t)
	casa.ip = "190.1.2.3"
	if st, m := casa.pedir("POST", "/api/sesion", map[string]string{"email": "diego@ejemplo.com", "clave": "una clave muy larga"}); st != 200 {
		t.Fatalf("entra desde su casa: %d %v", st, m)
	}
	malo := e.navegador(t)
	malo.ip = "6.6.6.6"
	for i := 0; i < 7; i++ {
		_, _ = malo.pedir("POST", "/api/sesion", map[string]string{"email": "diego@ejemplo.com", "clave": "mala mala mala"})
	}
	// Desde una IP nueva, ese email sigue frenado (aunque acierte).
	otro := e.navegador(t)
	otro.ip = "7.7.7.7"
	if st, _ := otro.pedir("POST", "/api/sesion", map[string]string{"email": "diego@ejemplo.com", "clave": "una clave muy larga"}); st != 429 {
		t.Errorf("desde una IP desconocida el freno por email sigue: %d", st)
	}
	// Desde la de siempre, entra.
	casa2 := e.navegador(t)
	casa2.ip = "190.1.2.3"
	if st, m := casa2.pedir("POST", "/api/sesion", map[string]string{"email": "diego@ejemplo.com", "clave": "una clave muy larga"}); st != 200 {
		t.Errorf("el dueño entra desde su IP de siempre: %d %v", st, m)
	}
}

// Un mail «de» un permitido que el servidor de correo marcó como falso queda retenido.
func TestElMailConRemitenteFalsoQuedaRetenido(t *testing.T) {
	e := armarCorreo(t, func(c *config.Config) { c.CorreoVerificar = true }) // lo que trae por defecto config.Leer
	pdf := pdfDe(t, "01_FA_21.pdf")
	raw := func(id, auth string) []byte {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		h := textproto.MIMEHeader{}
		h.Set("Content-Type", `application/pdf; name="f.pdf"`)
		h.Set("Content-Disposition", `attachment; filename="f.pdf"`)
		p, _ := mw.CreatePart(h)
		_, _ = p.Write(pdf)
		mw.Close()
		cab := "From: juan@cliente.com\r\nTo: facturas@estudio.com.ar\r\nSubject: factura\r\nMessage-ID: <" + id + "@x>\r\n"
		if auth != "" {
			cab = "Authentication-Results: " + auth + "\r\n" + cab
		}
		return append([]byte(cab+"MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary="+mw.Boundary()+"\r\n\r\n"), b.Bytes()...)
	}
	recibir := func(id, auth string) string {
		m, err := correo.Leer(raw(id, auth), correo.Limites{})
		if err != nil {
			t.Fatal(err)
		}
		r, err := e.app.RecibirCorreo(context.Background(), m, "imap")
		if err != nil {
			t.Fatal(err)
		}
		return r.Estado + " " + r.Motivo
	}
	if got := recibir("falso", "mx.google.com; spf=pass smtp.mailfrom=x@malo.com; dmarc=fail header.from=cliente.com"); !strings.HasPrefix(got, app.CorreoRetenido) || !strings.Contains(got, "no se pudo comprobar") {
		t.Errorf("remitente falso: %q", got)
	}
	if got := recibir("bueno", "mx.google.com; dkim=pass header.d=cliente.com; dmarc=pass header.from=cliente.com"); strings.HasPrefix(got, app.CorreoRetenido) {
		t.Errorf("remitente comprobado: %q", got)
	}
	if got := recibir("sin-dato", ""); strings.HasPrefix(got, app.CorreoRetenido) {
		t.Errorf("sin cabecera entra como siempre: %q", got)
	}
}
