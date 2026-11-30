package correo

import "strings"

// Resultado de mirar si el mail lo mandó de verdad el dominio del From.
const (
	AutenticacionOK      = "ok"    // DMARC, DKIM o SPF aprobados para el dominio del remitente
	AutenticacionFallida = "fallo" // el servidor que recibió el mail lo comprobó y no dio
	AutenticacionSinDato = ""      // el servidor no anotó nada: no se puede saber
)

// Autenticacion lee la cabecera Authentication-Results que anota el servidor que recibió el mail
// (Gmail, Cloudflare, el proveedor) y dice si el dominio del From quedó comprobado. El From lo
// escribe quien manda: sin esto, cualquiera puede mandar un mail «de» un remitente permitido.
//
// Vale solo la primera cabecera (cada servidor la agrega arriba de todo; las de más abajo las pudo
// escribir el remitente). Alcanza con que DMARC apruebe, o que DKIM o SPF aprueben para el mismo
// dominio del From (o uno de sus subdominios, o el dominio del que el From es subdominio).
func Autenticacion(cabeceras []string, de string) string {
	if len(cabeceras) == 0 || strings.TrimSpace(cabeceras[0]) == "" {
		return AutenticacionSinDato
	}
	dom := dominio(de)
	if dom == "" {
		return AutenticacionFallida
	}
	partes := strings.Split(sinComentarios(cabeceras[0]), ";")
	if len(partes) < 2 {
		return AutenticacionSinDato // solo el nombre del servidor, o "none": no comprobó nada
	}
	hubo := false
	for _, p := range partes[1:] {
		campos := strings.Fields(strings.ToLower(p))
		if len(campos) == 0 {
			continue
		}
		metodo, res, ok := strings.Cut(campos[0], "=")
		if !ok {
			continue
		}
		props := map[string]string{}
		for _, c := range campos[1:] {
			if k, v, ok := strings.Cut(c, "="); ok {
				props[k] = strings.Trim(v, `"<>`)
			}
		}
		switch metodo {
		case "dmarc":
			hubo = true
			if res == "pass" && (props["header.from"] == "" || alineado(props["header.from"], dom)) {
				return AutenticacionOK
			}
		case "dkim":
			hubo = true
			d := props["header.d"]
			if d == "" {
				d = dominio(props["header.i"])
			}
			if res == "pass" && alineado(d, dom) {
				return AutenticacionOK
			}
		case "spf":
			hubo = true
			d := props["smtp.mailfrom"]
			if strings.Contains(d, "@") {
				d = dominio(d)
			}
			if res == "pass" && alineado(d, dom) {
				return AutenticacionOK
			}
		}
	}
	if !hubo {
		return AutenticacionSinDato
	}
	return AutenticacionFallida
}

// alineado: el dominio comprobado es el del From, o uno es subdominio del otro (mail.estudio.com.ar
// firma por estudio.com.ar). No alcanza con compartir el final: tienen que ser al menos tres
// etiquetas en común cuando el dominio termina en un país (com.ar), o dos si no.
func alineado(comprobado, from string) bool {
	comprobado, from = strings.Trim(strings.ToLower(comprobado), "."), strings.Trim(strings.ToLower(from), ".")
	if comprobado == "" || from == "" {
		return false
	}
	if comprobado == from {
		return true
	}
	corto, largo := comprobado, from
	if len(corto) > len(largo) {
		corto, largo = largo, corto
	}
	if !strings.HasSuffix(largo, "."+corto) {
		return false
	}
	// El más corto tiene que ser un dominio registrable, no un sufijo público (com.ar, co.uk, com).
	et := strings.Split(corto, ".")
	if len(et) < 2 {
		return false
	}
	if len(et) == 2 && len(et[1]) == 2 && len(et[0]) <= 3 {
		return false // com.ar, gob.ar, co.uk, org.uy...
	}
	return true
}

// sinComentarios saca los (comentarios) de una cabecera.
func sinComentarios(s string) string {
	var b strings.Builder
	nivel := 0
	for _, r := range s {
		switch {
		case r == '(':
			nivel++
		case r == ')' && nivel > 0:
			nivel--
		case nivel == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}
