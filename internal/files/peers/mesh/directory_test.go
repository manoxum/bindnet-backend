package mesh

import (
	"testing"

	"bindnet/backend/internal/pairing"
)

func TestUsesMeshFollowsOfferAllWhenMeshNotSet(t *testing.T) {
	// Quem já tinha OfferAll (Tudo) continua a ver a malha sem mexer em nada.
	withAll := pairing.Pairing{Mobile: true, OfferEnabled: true, OfferAll: true}
	if !UsesMesh(withAll) {
		t.Fatal("OfferAll=true devia continuar a dar acesso à malha")
	}
	withoutAll := pairing.Pairing{Mobile: true, OfferEnabled: true, OfferAll: false}
	if UsesMesh(withoutAll) {
		t.Fatal("sem OfferAll nem OfferMesh não devia dar acesso à malha")
	}
}

func TestUsesMeshExplicitOfferMesh(t *testing.T) {
	yes, no := true, false
	grantedOnly := pairing.Pairing{Mobile: true, OfferEnabled: true, OfferAll: false, OfferMesh: &yes}
	if !UsesMesh(grantedOnly) {
		t.Fatal("OfferMesh=true devia dar acesso à malha mesmo sem OfferAll")
	}
	revoked := pairing.Pairing{Mobile: true, OfferEnabled: true, OfferAll: true, OfferMesh: &no}
	if UsesMesh(revoked) {
		t.Fatal("OfferMesh=false devia tirar o acesso à malha mesmo com OfferAll")
	}
}

func TestUsesMeshRequiresMobileAndOfferEnabled(t *testing.T) {
	yes := true
	notMobile := pairing.Pairing{Mobile: false, OfferEnabled: true, OfferAll: true, OfferMesh: &yes}
	if UsesMesh(notMobile) {
		t.Fatal("um computador nunca usa a malha como celular")
	}
	offerDisabled := pairing.Pairing{Mobile: true, OfferEnabled: false, OfferAll: true, OfferMesh: &yes}
	if UsesMesh(offerDisabled) {
		t.Fatal("sem oferta ligada não há acesso à malha")
	}
}
