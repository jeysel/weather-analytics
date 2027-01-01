#!/usr/bin/env bash
# Validação de produção de weather.jeysel.dev (spec 051).
# Requer apenas curl + utilitários padrão POSIX.
# Respeita docs/steering/weather-analytics.md: 1 pedido por vez, pausa >= 2 s,
# parada imediata em HTTP 403 ou 429.
#
# Uso:
#   ./scripts/validar-producao.sh [--apos-csp] [BASE_URL]

set -euo pipefail

CHECK_CLEAN_CSP=0
BASE_URL="https://weather.jeysel.dev"

for arg in "$@"; do
  case "$arg" in
    --apos-csp) CHECK_CLEAN_CSP=1 ;;
    http://*|https://*) BASE_URL="${arg%/}" ;;
    *)
      echo "Uso: $0 [--apos-csp] [BASE_URL]" >&2
      exit 2
      ;;
  esac
done

BROWSER_UA="Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

PASS=0
FAIL=0

record() {
  local status="$1"
  local label="$2"
  local detail="$3"
  if [[ "$status" == "OK" ]]; then
    PASS=$((PASS + 1))
    printf "[OK]    %-44s %s\n" "$label" "$detail"
  else
    FAIL=$((FAIL + 1))
    printf "[FALHA] %-44s %s\n" "$label" "$detail"
  fi
}

# Faz 1 pedido HTTP por vez, pausa 2 s e aborta imediatamente em 403/429.
LAST_CODE=""
LAST_TIME=""
LAST_HDR="$TMP_DIR/hdr.txt"
LAST_BODY="$TMP_DIR/body.txt"

do_req() {
  local path="$1"
  shift
  : > "$LAST_HDR"
  : > "$LAST_BODY"
  local meta
  meta=$(curl -sS -D "$LAST_HDR" -o "$LAST_BODY" -w '%{http_code} %{time_total}' "$@" "${BASE_URL}${path}")
  LAST_CODE="${meta%% *}"
  LAST_TIME="${meta#* }"
  if [[ "$LAST_CODE" == "403" || "$LAST_CODE" == "429" || -z "$LAST_CODE" ]]; then
    echo "ABORTADO: ${BASE_URL}${path} retornou HTTP '${LAST_CODE}' (limite/bloqueio detectado)." >&2
    exit 3
  fi
  sleep 2
}

get_hdr() {
  local name="$1"
  awk -F': ' -v key="$name" 'tolower($1)==tolower(key) { sub(/\r$/, "", $2); print $2 }' "$LAST_HDR" | tail -n 1
}

count_hdr() {
  local name="$1"
  awk -F': ' -v key="$name" 'tolower($1)==tolower(key) { c++ } END { print c+0 }' "$LAST_HDR"
}

echo "Validando ${BASE_URL} (pausa de 2 s entre pedidos)..."
echo ""

# 1. /health e /ready -> 200 e no-store
for ep in /health /ready; do
  do_req "$ep"
  cc=$(get_hdr "cache-control")
  if [[ "$LAST_CODE" == "200" && "$cc" == *"no-store"* ]]; then
    record "OK" "$ep" "HTTP $LAST_CODE | cache-control=$cc | ${LAST_TIME}s"
  else
    record "FALHA" "$ep" "HTTP $LAST_CODE | cache-control='$cc' (esperado 200 + no-store)"
  fi
done

# 2. 6 páginas + /cidades/florianopolis + /docs -> 200
for pg in / /mapa /cidades /comparativo /alertas /metodologia /cidades/florianopolis /docs; do
  do_req "$pg"
  if [[ "$LAST_CODE" == "200" ]]; then
    record "OK" "GET $pg" "HTTP $LAST_CODE | ${LAST_TIME}s"
  else
    record "FALHA" "GET $pg" "HTTP $LAST_CODE (esperado 200)"
  fi
done

# 3. Rota inexistente -> 404
do_req "/rota-inexistente-validacao-051"
if [[ "$LAST_CODE" == "404" ]]; then
  record "OK" "Rota inexistente" "HTTP 404"
else
  record "FALHA" "Rota inexistente" "HTTP $LAST_CODE (esperado 404)"
fi

# 4. HTML da página inicial (UA de navegador): id="home-main" presente; beacon.min.js ausente + CSP
do_req "/" -A "$BROWSER_UA" -H "Accept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
has_home_main=0
has_beacon=0
grep -q 'id="home-main"' "$LAST_BODY" && has_home_main=1 || true
grep -qiE 'beacon\.min\.js|cloudflareinsights' "$LAST_BODY" && has_beacon=1 || true

if [[ "$LAST_CODE" == "200" && "$has_home_main" == "1" && "$has_beacon" == "0" ]]; then
  record "OK" "Home HTML (UA navegador)" 'id="home-main" presente; beacon.min.js ausente'
else
  record "FALHA" "Home HTML (UA navegador)" "HTTP=$LAST_CODE home-main=$has_home_main beacon=$has_beacon"
fi

# 4b. CSP: exatamente 1 header; com --apos-csp, sem os 3 domínios removidos
csp_count=$(count_hdr "content-security-policy")
csp_val=$(get_hdr "content-security-policy")
if [[ "$csp_count" != "1" ]]; then
  record "FALHA" "CSP (quantidade)" "encontrados $csp_count headers Content-Security-Policy (esperado 1)"
elif [[ "$CHECK_CLEAN_CSP" == "1" ]]; then
  if printf '%s' "$csp_val" | grep -qiE 'googletagmanager\.com|google-analytics\.com|cdn\.jsdelivr\.net'; then
    record "FALHA" "CSP (limpa)" "ainda contém domínio legado: $csp_val"
  else
    record "OK" "CSP (única e limpa)" "1 header, sem GA/GTM/jsdelivr"
  fi
else
  record "OK" "CSP (única)" "1 header presente"
fi

# 5. /api/v1/ref/pipeline-health (3 chamadas): 200, no-store, < 0,4 s a partir da 2ª
for i in 1 2 3; do
  do_req "/api/v1/ref/pipeline-health"
  cc=$(get_hdr "cache-control")
  if [[ "$i" == "1" ]]; then
    if [[ "$LAST_CODE" == "200" && "$cc" == *"no-store"* ]]; then
      record "OK" "pipeline-health #$i" "HTTP 200 | no-store | ${LAST_TIME}s"
    else
      record "FALHA" "pipeline-health #$i" "HTTP $LAST_CODE | cache-control='$cc' | ${LAST_TIME}s"
    fi
  else
    fast=$(awk -v t="$LAST_TIME" 'BEGIN { print (t+0 < 0.4) ? 1 : 0 }')
    if [[ "$LAST_CODE" == "200" && "$cc" == *"no-store"* && "$fast" == "1" ]]; then
      record "OK" "pipeline-health #$i" "HTTP 200 | no-store | ${LAST_TIME}s (< 0,4s)"
    else
      record "FALHA" "pipeline-health #$i" "HTTP $LAST_CODE | cache-control='$cc' | ${LAST_TIME}s (esperado < 0,4s)"
    fi
  fi
done

# 6. /api/v1/home/resumo (2 chamadas): segunda com cf-cache-status: HIT
do_req "/api/v1/home/resumo" -H "Accept-Encoding: br, gzip"
cf1=$(get_hdr "cf-cache-status")
do_req "/api/v1/home/resumo" -H "Accept-Encoding: br, gzip"
cf2=$(get_hdr "cf-cache-status")
if [[ "$LAST_CODE" == "200" && "$cf2" == "HIT" ]]; then
  record "OK" "/api/v1/home/resumo (2x)" "1ª=$cf1 | 2ª=$cf2 (${LAST_TIME}s)"
else
  record "FALHA" "/api/v1/home/resumo (2x)" "HTTP $LAST_CODE | 1ª='$cf1' | 2ª='$cf2' (esperado HIT)"
fi

# 7. GeoJSON: max-age=86400, ETag presente e 304 com If-None-Match
do_req "/static/api/sc-municipios.geojson" -H "Accept-Encoding: br, gzip"
geo_cc=$(get_hdr "cache-control")
geo_etag=$(get_hdr "etag")
geo_enc=$(get_hdr "content-encoding")
if [[ "$LAST_CODE" == "200" && "$geo_cc" == *"max-age=86400"* && -n "$geo_etag" ]]; then
  record "OK" "GeoJSON 200 (Cache-Control + ETag)" "cc='$geo_cc' | etag=$geo_etag | enc=$geo_enc"
  do_req "/static/api/sc-municipios.geojson" -H "Accept-Encoding: br, gzip" -H "If-None-Match: $geo_etag"
  if [[ "$LAST_CODE" == "304" ]]; then
    record "OK" "GeoJSON 304 (If-None-Match)" "HTTP 304 com If-None-Match: $geo_etag"
  else
    record "FALHA" "GeoJSON 304 (If-None-Match)" "HTTP $LAST_CODE (esperado 304) com If-None-Match: $geo_etag"
  fi
else
  record "FALHA" "GeoJSON 200 (Cache-Control + ETag)" "HTTP $LAST_CODE | cc='$geo_cc' | etag='$geo_etag' | enc='$geo_enc'"
  record "FALHA" "GeoJSON 304 (If-None-Match)" "pulado: ETag ausente na resposta 200"
fi

echo ""
echo "Resumo: ${PASS} OK, ${FAIL} FALHA(s)."
[[ "$FAIL" == "0" ]]
