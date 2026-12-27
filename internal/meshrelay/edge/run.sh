#!/bin/sh
# Ensaio da repartilha com tres nginx reais: run.sh <pasta vazia>. Tudo corre na
# rede isolada de um contentor, sem portas publicadas e sem tocar na instalacao.
set -eu
dir=$(cd "$1" && pwd); image=nginx:1.27-alpine; net=bindnet-relay-edge
cd "$(dirname "$0")"
CGO_ENABLED=0 go test -c -o "$dir/edge.test" .
BINDNET_NGINX_DIR="$dir" "$dir/edge.test" -test.run '^TestPrepare'
printf 'worker_processes 2;\nevents { worker_connections 1024; }\nhttp { access_log off; include /etc/nginx/conf.d/*.conf; }\n' > "$dir/nginx.conf"
trap 'docker rm -f $net $net-a $net-b $net-c $net-t >/dev/null 2>&1 || true' EXIT
# Todas as combinacoes de caminhos: so a sintaxe, sem ligar a nada.
docker run --rm --name $net-t --network none -v "$dir/nginx.conf:/etc/nginx/nginx.conf:ro" -v "$dir/syntax/conf.d:/etc/nginx/conf.d:ro" \
  -v "$dir/syntax/ssl:/etc/nginx/ssl:ro" "$image" nginx -t
docker run -d --rm --name $net --network none "$image" sleep 600 >/dev/null
for node in a b c; do
  docker run -d --rm --name $net-$node --network container:$net -v "$dir/nginx.conf:/etc/nginx/nginx.conf:ro" \
    -v "$dir/$node/conf.d:/etc/nginx/conf.d:ro" -v "$dir/$node/ssl:/etc/nginx/ssl:ro" "$image" nginx -g 'daemon off;' >/dev/null
done
docker run --rm --network container:$net -v "$dir:/ensaio:ro" -e BINDNET_NGINX_DIR=/ensaio "$image" /ensaio/edge.test -test.v -test.run "${EDGE:-^TestEdge}" || {
  for node in a b c; do docker logs --tail 5 $net-$node; done; exit 1; }
