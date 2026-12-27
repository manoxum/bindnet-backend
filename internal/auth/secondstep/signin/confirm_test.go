package signin_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/auth/secondstep"
)

// O terminal e outros acessos sensiveis pedem a mesma prova das configuracoes.
func TestConfirmAlsoAsksTheSecondStep(t *testing.T) {
	p := open(t)
	session := p.enter(nil)
	confirm := func(proof secondstep.Proof) *secondstep.Refusal {
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		request.AddCookie(session)
		var refusal *secondstep.Refusal
		if err := p.admin.Confirm(request, proof); err != nil && !errors.As(err, &refusal) {
			t.Fatal(err)
		}
		return refusal
	}
	if refusal := confirm(secondstep.Proof{Password: password}); refusal != nil {
		t.Fatalf("sem segundo passo a senha chega: %v", refusal)
	}
	secret, _ := p.enableCode(session, nil)
	p.later()
	if refusal := confirm(secondstep.Proof{Password: password}); refusal == nil || refusal.Status != http.StatusForbidden || len(refusal.Methods) == 0 {
		t.Fatalf("so com a senha tinha de faltar o segundo passo: %+v", refusal)
	}
	if refusal := confirm(secondstep.Proof{Password: "errada", Answer: secondstep.Answer{Code: code(secret, 0)}}); refusal == nil || len(refusal.Methods) != 0 {
		t.Fatalf("a senha errada nao pode dizer que meios ha: %+v", refusal)
	}
	if refusal := confirm(secondstep.Proof{Password: password, Answer: secondstep.Answer{Code: code(secret, 0)}}); refusal != nil {
		t.Fatalf("com as duas provas devia servir: %v", refusal)
	}
}
