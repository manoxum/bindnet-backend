package invites

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/signing"
)

func proofWith(t *testing.T, secret, id string, phone signing.Party) string {
	raw, err := base64.RawURLEncoding.DecodeString(secret)
	if err != nil || len(raw) != 16 {
		t.Fatalf("segredo de %d bytes: %v", len(raw), err)
	}
	return signing.PhoneProof(hex.EncodeToString(raw), id, phone)
}

func TestAnInviteServesOnceAndInTime(t *testing.T) {
	all, now, phone := &Invites{}, time.Now(), signing.Party{PublicKey: "aa", Fingerprint: "f", CA: "ca"}
	secret, until := all.New(now)
	proof := proofWith(t, secret, "id", phone)
	other := phone
	other.PublicKey = "bb" // o intermediario troca a chave e aproveita a prova
	if _, ok := all.Take("id", other, proof, now); ok {
		t.Fatal("aceitou a prova com outra chave")
	}
	if _, ok := all.Take("outro", phone, proof, now); ok {
		t.Fatal("aceitou a prova noutro pedido")
	}
	if _, ok := all.Take("id", phone, proof, now); !ok {
		t.Fatal("recusou o convite verdadeiro")
	}
	if _, ok := all.Take("id", phone, proof, now); ok {
		t.Fatal("o convite serviu duas vezes")
	}
	late, _ := all.New(now)
	if _, ok := all.Take("id", phone, proofWith(t, late, "id", phone), until); ok {
		t.Fatal("aceitou um convite fora do prazo")
	}
}

func TestOldInvitesLeave(t *testing.T) {
	all, now, phone := &Invites{}, time.Now(), signing.Party{}
	first, _ := all.New(now)
	for range maxLive {
		all.New(now)
	}
	if _, ok := all.Take("id", phone, proofWith(t, first, "id", phone), now); ok || len(all.live) != maxLive {
		t.Fatalf("ficaram %d convites", len(all.live))
	}
}
