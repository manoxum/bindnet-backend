package panel

import (
	"testing"

	"bindnet/backend/internal/routerconn"
)

func ptr[T any](v T) *T { return &v }

func TestMergeCredentialsFirstSaveNeedsEverything(t *testing.T) {
	_, err := mergeCredentials(routerconn.Credentials{}, false, credentialsRequest{Host: ptr("192.168.1.1")})
	if err != errFirstSaveIncomplete {
		t.Fatalf("esperava errFirstSaveIncomplete, veio %v", err)
	}
}

func TestMergeCredentialsFirstSaveComplete(t *testing.T) {
	req := credentialsRequest{Host: ptr("192.168.1.1"), Port: ptr(23), Username: ptr("admin"), Password: ptr("segredo")}
	got, err := mergeCredentials(routerconn.Credentials{}, false, req)
	if err != nil {
		t.Fatalf("mergeCredentials: %v", err)
	}
	if got.Host != "192.168.1.1" || got.Port != 23 || got.Username != "admin" || got.Password != "segredo" {
		t.Fatalf("got %+v", got)
	}
}

// Trocar só a senha: host/porta/utilizador ausentes mantêm o que já estava.
func TestMergeCredentialsKeepsAbsentFields(t *testing.T) {
	current := routerconn.Credentials{Host: "192.168.1.1", Port: 23, Username: "admin", Password: "antiga"}
	got, err := mergeCredentials(current, true, credentialsRequest{Password: ptr("nova")})
	if err != nil {
		t.Fatalf("mergeCredentials: %v", err)
	}
	if got.Host != current.Host || got.Port != current.Port || got.Username != current.Username {
		t.Fatalf("mexeu em campos ausentes: %+v", got)
	}
	if got.Password != "nova" {
		t.Fatalf("senha não trocou: %+v", got)
	}
}

// Senha vazia (campo presente, mas "") mantém a atual - mesma regra dos
// outros segredos do painel (AGENTS.md: campo vazio mantém o valor).
func TestMergeCredentialsEmptyPasswordKeepsCurrent(t *testing.T) {
	current := routerconn.Credentials{Host: "192.168.1.1", Port: 23, Username: "admin", Password: "antiga"}
	got, err := mergeCredentials(current, true, credentialsRequest{Password: ptr("")})
	if err != nil {
		t.Fatalf("mergeCredentials: %v", err)
	}
	if got.Password != "antiga" {
		t.Fatalf("senha devia manter-se, veio %q", got.Password)
	}
}
