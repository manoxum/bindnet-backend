package tunnels

import (
	"strings"
	"testing"

	"bindnet/backend/internal/meshtunnel/zones"
)

var mesh = zones.New([]string{"eu.bnet.com"}, nil)

func aliased(all []Tunnel, chosen map[string][]string, taken ...string) map[string]Tunnel {
	got := map[string]Tunnel{}
	found, _ := Aliases(all, "local.com", mesh, taken, chosen, nil)
	for _, one := range found {
		got[one.Domain] = one
	}
	return got
}

func TestAliasesNeverTakeANameFromThisComputer(t *testing.T) {
	names := []string{"ana.bnet.com", "loja.ana.bnet.com", "flow.ana.bnet.com", "x.meu.ana.bnet.com", "bindnet.ana.bnet.com", "admin.ana.bnet.com", "wpad.ana.bnet.com", "dois.ana.bnet.com", "a.tres.ana.bnet.com", "quatro.ana.bnet.com"}
	ana := Tunnel{Domain: "ana.bnet.com", Pairing: "1", Names: append(names, "surpresa.ana.bnet.com")}
	got := aliased([]Tunnel{ana, {Domain: "d.bnet.com", Pairing: "3", Via: "B", Names: []string{"z.d.bnet.com"}}},
		// O 2 esta desligado: nao tem tunel, mas os nomes que lhe deram continuam dele.
		map[string][]string{"1": names, "2": {"dois.rui.bnet.com", "tres.rui.bnet.com", "x.quatro.rui.bnet.com"}, "3": {"z.d.bnet.com"}},
		"app.flow.local.com", "*.meu.local.com", "admin.bindnet.local.com")
	if len(got) != 1 || got["loja.local.com"].Target != "loja.ana.bnet.com" {
		t.Fatalf("nomes = %+v", got)
	}
}

func TestAutomaticNamesYieldToAChoiceAndToEachOther(t *testing.T) {
	ana, rui := []string{"loja.ana.bnet.com", "flow.ana.bnet.com", "so.ana.bnet.com"}, []string{"loja.rui.bnet.com", "flow.rui.bnet.com"}
	all := []Tunnel{{Domain: "ana.bnet.com", Pairing: "1", Names: ana}, {Domain: "rui.bnet.com", Pairing: "2", Names: rui}}
	got := map[string]string{}
	found, refused := Aliases(all, "local.com", mesh, []string{"meu.local.com"}, map[string][]string{"2": {"loja.rui.bnet.com"}}, map[string][]string{"1": ana, "2": rui})
	if refused != (Refusals{Disputed: 3}) {
		t.Fatalf("recusas = %+v", refused)
	}
	for _, one := range found {
		got[one.Domain] = one.Target
	}
	if len(got) != 2 || got["loja.local.com"] != "loja.rui.bnet.com" || got["so.local.com"] != "so.ana.bnet.com" {
		t.Fatalf("nomes = %v", got)
	}
}

func TestTheMoreSpecificAliasWins(t *testing.T) {
	names := []string{"loja.ana.bnet.com", "admin.loja.ana.bnet.com"}
	got := aliased([]Tunnel{{Domain: "ana.bnet.com", Pairing: "1", Names: names}}, map[string][]string{"1": names})
	if site := Render(got["loja.local.com"]); !strings.Contains(site, `~^(?!(?:[a-z0-9-]+\.)*(?:admin\.loja\.local\.com)$)(?<tunnel_name>`) {
		t.Fatalf("o site de cima ficou com o nome de baixo:\n%s", site)
	}
}

func TestAnAliasAsksTheOwnerByHisName(t *testing.T) {
	names := []string{"admin.loja.ana.bnet.com"}
	one := aliased([]Tunnel{{Domain: "ana.bnet.com", Pairing: "1", Names: names}}, map[string][]string{"1": names})["admin.loja.local.com"]
	site := Render(one)
	for _, want := range []string{
		`server_name ~^(?<tunnel_name>(?:[a-z0-9-]+\.)*admin\.loja)\.local\.com$;`,
		`set $tunnel_host "${tunnel_name}.ana.bnet.com";`,
		"proxy_set_header X-Bindnet-Host $tunnel_host;", "proxy_set_header Host $tunnel_host;",
		`proxy_redirect "~^https?://((?:[a-z0-9-]+\.)*admin\.loja)\.ana\.bnet\.com(/.*)?$" $scheme://$1.local.com$2;`,
		"if ($http_service_worker) { return 403; }", "proxy_hide_header Strict-Transport-Security;",
	} {
		if strings.Count(site, want) != 2 {
			t.Errorf("falta %q:\n%s", want, site)
		}
	}
	if plain := Render(Tunnel{Domain: "ana.bnet.com"}); strings.Contains(plain, "tunnel_host") || strings.Contains(plain, "cookie") {
		t.Errorf("um tunel da malha mudou:\n%s", plain)
	}
}

// Um site que ocupa um dominio inteiro so fecha os nomes desse dominio, e a recusa fica contada.
func TestAWildcardSiteOnlyClosesItsOwnDomain(t *testing.T) {
	names := []string{"loja.ana.bnet.com", "flow.ana.bnet.com"}
	all, auto := []Tunnel{{Domain: "ana.bnet.com", Pairing: "1", Names: names}}, map[string][]string{"1": names}
	for taken, want := range map[string]int{"*.00.bnet.com": 2, "*.local.com": 0} {
		found, refused := Aliases(all, "local.com", mesh, []string{taken}, nil, auto)
		if len(found) != want || refused.Taken != 2-want {
			t.Errorf("%s: %d nomes, %+v", taken, len(found), refused)
		}
	}
}

// Um no que anuncia cada servico a parte tem um tunel por servico: o nome sai da zona dele, e nao do tunel.
func TestATunnelPerServiceKeepsTheWholeName(t *testing.T) {
	names := []string{"loja.ana.bnet.com", "flow.ana.bnet.com", "app.flow.ana.bnet.com", "ana.bnet.com", "fora.exemplo.com"}
	all := []Tunnel{
		{Domain: "loja.ana.bnet.com", Pairing: "1", Names: names[:1]},
		{Domain: "flow.ana.bnet.com", Pairing: "1", Names: names[1:3]},
		{Domain: "ana.bnet.com", Pairing: "1", Names: names[3:4]},
		{Domain: "fora.exemplo.com", Pairing: "1", Names: names[4:]},
	}
	found, refused := Aliases(all, "local.com", mesh, nil, nil, map[string][]string{"1": names})
	got := map[string]string{}
	for _, one := range found {
		got[one.Domain] = one.Target
	}
	if len(got) != 3 || got["loja.local.com"] != names[0] || got["flow.local.com"] != names[1] || got["app.flow.local.com"] != names[2] {
		t.Fatalf("nomes = %v", got)
	}
	if refused != (Refusals{Bare: 2}) {
		t.Fatalf("recusas = %+v", refused)
	}
}
