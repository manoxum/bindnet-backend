package model

import "testing"

func TestShowsMeshMapFollowsOfferAllByDefault(t *testing.T) {
	// Quem já tinha "Tudo" (OfferAll) continua a ver o Mapa completo sem
	// precisar de tocar no interruptor novo (OfferMesh continua nil).
	withAll := Pairing{OfferAll: true}
	if !withAll.ShowsMeshMap() {
		t.Fatal("OfferAll=true, OfferMesh nil: devia ver o mapa")
	}
	withoutAll := Pairing{OfferAll: false}
	if withoutAll.ShowsMeshMap() {
		t.Fatal("OfferAll=false, OfferMesh nil: não devia ver o mapa")
	}
}

func TestShowsMeshMapExplicitOverridesOfferAll(t *testing.T) {
	no := false
	grantedOnly := Pairing{OfferAll: true, OfferMesh: &no}
	if grantedOnly.ShowsMeshMap() {
		t.Fatal("OfferMesh=false devia prevalecer sobre OfferAll=true")
	}
	yes := true
	meshOnly := Pairing{OfferAll: false, OfferMesh: &yes}
	if !meshOnly.ShowsMeshMap() {
		t.Fatal("OfferMesh=true devia dar o mapa mesmo sem OfferAll")
	}
}
