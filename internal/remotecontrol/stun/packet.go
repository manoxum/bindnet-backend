package stun

import (
	"bytes"
	"encoding/binary"
	"net/netip"
)

const cookie = 0x2112A442

// IDSize e o tamanho do numero de cada pergunta.
const IDSize = 12

// Query e a pergunta «por onde me ves?» (BINDING, RFC 8489) com o numero id.
func Query(id [IDSize]byte) []byte {
	query := make([]byte, 20)
	binary.BigEndian.PutUint16(query, 1)
	binary.BigEndian.PutUint32(query[4:], cookie)
	copy(query[8:], id[:])
	return query
}

// AnswerID e o numero da pergunta a que o pacote responde; false se nao for uma resposta.
func AnswerID(packet []byte) (id [IDSize]byte, ok bool) {
	if len(packet) < 20 || binary.BigEndian.Uint16(packet) != 0x0101 || binary.BigEndian.Uint32(packet[4:]) != cookie {
		return id, false
	}
	copy(id[:], packet[8:20])
	return id, true
}

// Mapped le o endereco (XOR-MAPPED-ADDRESS, RFC 8489) da resposta a esta pergunta.
func Mapped(packet, id []byte) (netip.AddrPort, bool) {
	none := netip.AddrPort{}
	if len(packet) < 20 || binary.BigEndian.Uint16(packet) != 0x0101 || binary.BigEndian.Uint32(packet[4:]) != cookie ||
		!bytes.Equal(packet[8:20], id) || int(binary.BigEndian.Uint16(packet[2:])) != len(packet)-20 {
		return none, false
	}
	for rest := packet[20:]; len(rest) >= 4; {
		kind, size := binary.BigEndian.Uint16(rest), int(binary.BigEndian.Uint16(rest[2:]))
		if len(rest) < 4+size {
			return none, false
		}
		if value := rest[4 : 4+size]; kind == 0x0020 && size == 8 && value[1] == 1 {
			ip := binary.BigEndian.Uint32(value[4:]) ^ cookie
			port := binary.BigEndian.Uint16(value[2:]) ^ cookie>>16
			return netip.AddrPortFrom(netip.AddrFrom4([4]byte{byte(ip >> 24), byte(ip >> 16), byte(ip >> 8), byte(ip)}), port), true
		}
		rest = rest[min(len(rest), 4+(size+3)/4*4):]
	}
	return none, false
}
