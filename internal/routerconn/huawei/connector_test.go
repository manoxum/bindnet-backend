package huawei

import (
	"context"
	"strings"
	"testing"

	"bindnet/backend/internal/routerconn"
)

// fixedCredentials substitui routerconn.Store nos ensaios: credenciais em
// memória, nunca a base de dados real.
type fixedCredentials routerconn.Credentials

func (f fixedCredentials) Get(ctx context.Context) (routerconn.Credentials, bool, error) {
	return routerconn.Credentials(f), true, nil
}

func newTestConnector(t *testing.T, responses map[string]string) Connector {
	t.Helper()
	host, port := fakeRouter(t, "admin", "senha-forte", responses)
	return Connector{Store: fixedCredentials{Host: host, Port: port, Username: "admin", Password: "senha-forte"}}
}

func TestListClients(t *testing.T) {
	connector := newTestConnector(t, map[string]string{
		cmdListDHCPUsers: "192.168.1.10    aa:bb:cc:dd:ee:ff  2026-01-01 10:00:00  phone1\n",
		cmdListWifiAssoc: "192.168.1.20    11:22:33:44:55:66  2026-01-01 10:00:00  laptop\n",
	})
	clients, err := connector.ListClients(context.Background())
	if err != nil {
		t.Fatalf("ListClients: %v", err)
	}
	if len(clients) != 2 {
		t.Fatalf("got %d clients: %+v", len(clients), clients)
	}
}

func TestListMacFilter(t *testing.T) {
	connector := newTestConnector(t, map[string]string{
		cmdShowMacFilter: "Mac filter mode : permit\naa:bb:cc:dd:ee:ff\n",
	})
	state, err := connector.ListMacFilter(context.Background())
	if err != nil {
		t.Fatalf("ListMacFilter: %v", err)
	}
	if state.Mode != FilterAllow || len(state.Entries) != 1 {
		t.Fatalf("got %+v", state)
	}
}

func TestLoginFailureWrongPassword(t *testing.T) {
	host, port := fakeRouter(t, "admin", "senha-certa", map[string]string{})
	connector := Connector{Store: fixedCredentials{Host: host, Port: port, Username: "admin", Password: "senha-errada"}}
	_, err := connector.ListClients(context.Background())
	if err == nil {
		t.Fatal("devia ter falhado com a senha errada")
	}
}

func TestSetMacFilterEntryAddAndRemove(t *testing.T) {
	connector := newTestConnector(t, map[string]string{
		cmdAddWifiFilter + "*": "",
		cmdDelWifiFilter + "*": "",
	})
	if err := connector.SetMacFilterEntry(context.Background(), "AA:BB:CC:DD:EE:FF", true); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := connector.SetMacFilterEntry(context.Background(), "AA:BB:CC:DD:EE:FF", false); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := connector.SetMacFilterEntry(context.Background(), "não-é-um-mac", true); err == nil {
		t.Fatal("devia recusar um MAC inválido sem chegar a ligar ao router")
	}
}

func TestSetFirewallBlock(t *testing.T) {
	connector := newTestConnector(t, map[string]string{
		cmdFirewallAdd + "*":    "",
		cmdFirewallDelete + "*": "",
	})
	if err := connector.SetFirewallBlock(context.Background(), "192.168.1.10", true); err != nil {
		t.Fatalf("block: %v", err)
	}
	if err := connector.SetFirewallBlock(context.Background(), "192.168.1.10", false); err != nil {
		t.Fatalf("unblock: %v", err)
	}
}

func TestEnableAllowListModeRejectsMismatch(t *testing.T) {
	connector := newTestConnector(t, map[string]string{
		cmdShowMacFilter: "Mac filter mode : disable\naa:bb:cc:dd:ee:ff\n11:22:33:44:55:66\n",
	})
	err := connector.EnableAllowListMode(context.Background(), []string{"aa:bb:cc:dd:ee:ff"})
	if err == nil {
		t.Fatal("devia recusar: faltava uma entrada na lista esperada")
	}
}

func TestEnableAllowListModeAcceptsMatch(t *testing.T) {
	connector := newTestConnector(t, map[string]string{
		cmdShowMacFilter: "Mac filter mode : disable\naa:bb:cc:dd:ee:ff\n",
		cmdEnableFilter:  "",
	})
	err := connector.EnableAllowListMode(context.Background(), []string{"aa:bb:cc:dd:ee:ff"})
	if err != nil {
		t.Fatalf("devia aceitar quando as entradas batem: %v", err)
	}
}

func TestErrorsNeverLeakPassword(t *testing.T) {
	host, port := fakeRouter(t, "admin", "senha-secreta-123", map[string]string{})
	connector := Connector{Store: fixedCredentials{Host: host, Port: port, Username: "admin", Password: "senha-errada-secreta-123"}}
	_, err := connector.ListClients(context.Background())
	if err == nil {
		t.Fatal("esperava erro")
	}
	if strings.Contains(err.Error(), "secreta-123") {
		t.Fatalf("o erro expôs a senha: %q", err.Error())
	}
}
