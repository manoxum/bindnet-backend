// trace.go liga o controle remoto e o ecrã externo ao rasto auditável
// (internal/trace): só o acordo e a senha/PIN, nunca o que se fez na sessão
// (rato, teclado, ecrã). As sessões em uso (início/fim) ficam em
// internal/remotecontrol/history, que já tem o estado para isso.
package remotecontrol

import "bindnet/backend/internal/trace"

// reportAgreement regista uma mudança de estado do acordo de controle ou ecrã
// externo com um nó (dono aceitou, pediu, recusou, ou o acordo acabou).
func reportAgreement(kind Kind, pairingID string, before, after Grant) {
	trace.Report(trace.Event{
		Channel:   kind.peer,
		Action:    "agreement_changed",
		Direction: directionOf(after.Mode),
		Result:    "ok",
		PairingID: pairingID,
		Object:    after.State,
		Details:   map[string]any{"from": before.State, "to": after.State, "mode": after.Mode, "near": after.Near},
	})
}

func directionOf(mode string) string {
	if mode == ModeReceive {
		return trace.In
	}
	return trace.Out
}

// reportAccess regista uma senha ou PIN confirmado ou falhado para entrar
// numa sessão de controle ou ecrã externo - nunca a própria senha. "method"
// em vez de algo com "pin": o rasto tira de propósito qualquer chave que
// soe a segredo (ver internal/trace.clean), e "pin" no fim do nome é uma delas.
func reportAccess(kind Kind, pairingID string, ok, byPIN bool, reason string) {
	action, result, method := "pin_failed", "failed", "password"
	if ok {
		action, result = "pin_verified", "ok"
	}
	if byPIN {
		method = "code"
	}
	trace.Report(trace.Event{Channel: kind.peer, Action: action, Direction: trace.In, Result: result,
		PairingID: pairingID, Reason: reason, Details: map[string]any{"method": method}})
}
