package firstrun

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"net/http"
)

//go:embed page.html
var source string

var pages = template.Must(template.New("page").Parse(source))

type view struct {
	// Action e para onde o formulario envia: sempre a porta de loopback.
	Action, Username, Domain, Error, Blocked string
	// FixedDomain: a instalacao ja tem dominio gravado.
	FixedDomain bool
	Done        *done
}

type done struct {
	Admin, Portal string
	CA            template.URL
}

func caLink(pem string) template.URL {
	return template.URL("data:application/x-x509-ca-cert;base64," + base64.StdEncoding.EncodeToString([]byte(pem)))
}

func render(w http.ResponseWriter, status int, data view) {
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Frame-Options", "DENY")
	// Sem Referrer-Policy restritiva: com ela o Origin do formulario viria "null".
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	w.WriteHeader(status)
	_ = pages.Execute(w, data)
}
