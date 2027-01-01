#!/bin/sh
# Ensaia o encontro pela internet direta com o NAT do Linux: duas casas, cada uma atras do
# seu router, e a "internet" entre elas, tudo dentro de um contentor descartavel sem rede.
# Nao toca na rede do computador. A imagem (IMAGE) so precisa de ip e iptables.
# Uso: run.sh <pasta para o binario do ensaio>
set -eu
IMAGE=${IMAGE:-zootakuxy/private:bindnet-worker-main-v0.1.0}
here=$(cd "$(dirname "$0")" && pwd)
if [ "${1:-}" != inside ]; then
  out=${1:?indique uma pasta}
  (cd "$here" && CGO_ENABLED=0 go test -c -o "$out/nat.test" .)
  exec docker run --rm --network none --cap-add NET_ADMIN --cap-add SYS_ADMIN --security-opt apparmor=unconfined \
    --tmpfs /run --memory 256m -v "$here:/ensaio:ro" -v "$out:/out:ro" \
    --entrypoint /bin/sh "$IMAGE" /ensaio/run.sh inside
fi

mount -o remount,rw /proc/sys # so para ip_forward, que e de cada rede isolada
ip netns add internet
ip -n internet link add wan type bridge
ip -n internet link set wan up
for address in 192.0.2.53/32 192.0.2.54/32 203.0.113.1/24 198.51.100.1/24; do ip -n internet addr add $address dev wan; done
ip netns exec internet sysctl -qw net.ipv4.ip_forward=1

# house <nome> <IP publico> <rede de casa>
house() {
  ip netns add "$1"; ip netns add "$1-router"
  ip link add wan netns "$1-router" type veth peer name "casa-$1" netns internet
  ip -n internet link set dev "casa-$1" master wan up
  ip link add lan netns "$1-router" type veth peer name eth0 netns "$1"
  ip -n "$1-router" addr add "$2/24" dev wan; ip -n "$1-router" addr add "$3.1/24" dev lan
  ip -n "$1" addr add "$3.2/24" dev eth0
  for link in wan lan; do ip -n "$1-router" link set $link up; done
  ip -n "$1" link set eth0 up; ip -n "$1" link set lo up
  ip -n "$1" route add default via "$3.1"; ip -n "$1-router" route add default via "${2%.*}.1"
  ip netns exec "$1-router" sysctl -qw net.ipv4.ip_forward=1
  # Como num router de casa: o que ninguem pediu nao entra.
  ip netns exec "$1-router" iptables -A INPUT -i wan -m conntrack ! --ctstate ESTABLISHED,RELATED -j DROP
}
house a 203.0.113.7 10.20.1
house b 198.51.100.9 10.20.2

ip netns exec internet env ROLE=stun /out/nat.test -test.run TestRole &
sleep 1
failed=0
try() { # try <nome> <se passa> <opcoes do NAT de a> <colam os dois> [quem cola 3 s depois] [firewall do router de a]
  for router in a b; do ip netns exec $router-router iptables -t nat -F; done
  ip netns exec a-router iptables -t nat -A POSTROUTING -o wan -j MASQUERADE $3
  ip netns exec b-router iptables -t nat -A POSTROUTING -o wan -j MASQUERADE
  ip netns exec a-router iptables -F INPUT
  [ "${6:-fecha}" = aberto ] || ip netns exec a-router iptables -A INPUT -i wan -m conntrack ! --ctstate ESTABLISHED,RELATED -j DROP
  export PATIENCE="${7:-12}"
  dir=$(mktemp -d /run/ensaio.XXXXXX)
  ip netns exec a env ROLE=a DIR="$dir" SEEK=1 LATE="$([ "${5:-}" = a ] && echo 3 || echo 0)" /out/nat.test -test.v -test.run TestRole > "$dir/a.log" 2>&1 & one=$!
  ip netns exec b env ROLE=b DIR="$dir" SEEK=$4 LATE="$([ "${5:-}" = b ] && echo 3 || echo 0)" /out/nat.test -test.v -test.run TestRole > "$dir/b.log" 2>&1 & two=$!
  got=sim; wait $one || got=nao; wait $two || got=nao
  echo "$1: encontraram-se: $got (esperado: $2)"; grep -h "nat_test" "$dir"/*.log || true
  [ "$got" = "$2" ] || failed=1
}
try "os dois colam" sim "" 1
try "os dois colam, a mais tarde" sim "" 1 a
# Um router (ou o computador do Docker) que nao deita fora o que nao conhece fica com a batida
# do outro na tabela e troca a porta de a: so resulta se a colar primeiro.
try "router de a sem firewall, a cola primeiro" sim "" 1 b aberto
try "router de a sem firewall, a cola depois" nao "" 1 a aberto
try "so um cola" nao "" 0
# Portas ao acaso em todas as 64 mil: nem a varredura. Num bloco por cliente, como nas operadoras, sim.
try "um dos NAT e simetrico" nao "--random-fully" 1
try "um dos NAT e simetrico, num bloco de portas" sim "-p udp --to-ports 31744-32255 --random-fully" 1 "" "" 40
exit $failed
