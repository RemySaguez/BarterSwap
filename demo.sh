#!/usr/bin/env bash
set -u

BASE_URL="${BASE_URL:-http://localhost:8080}"
BODY_FILE="${TMPDIR:-/tmp}/barterswap_demo_body.json"

json_field() {
	local field=$1
	sed -n "s/.*\"${field}\":\([0-9][0-9]*\).*/\1/p" "$BODY_FILE" | head -n 1
}

request() {
	local method=$1
	local path=$2
	local user_id=$3
	local body=$4

	local args=(-sS -o "$BODY_FILE" -w "%{http_code}" -X "$method" "${BASE_URL}${path}")
	if [ -n "$user_id" ]; then
		args+=(-H "X-User-ID: ${user_id}")
	fi
	if [ -n "$body" ]; then
		args+=(-H "Content-Type: application/json" -d "$body")
	fi

	curl "${args[@]}"
}

expect_status() {
	local label=$1
	local want=$2
	local got=$3

	if [ "$got" != "$want" ]; then
		echo "ECHEC ${label}: HTTP ${got} (attendu ${want})"
		cat "$BODY_FILE"
		echo
		exit 1
	fi
	echo "OK   ${label} (HTTP ${got})"
}

show_body() {
	if [ -s "$BODY_FILE" ]; then
		cat "$BODY_FILE"
		echo
	fi
}

echo "BarterSwap demo sur ${BASE_URL}"
echo

echo "== 1. Health =="
code=$(request GET /health "" "")
expect_status "GET /health" 200 "$code"
show_body

echo "== 2. Créer un utilisateur =="
code=$(request POST /api/users "" '{"pseudo":"alice","ville":"Lyon","bio":"Demo"}')
expect_status "POST /api/users alice" 201 "$code"
alice_id=$(json_field id)
show_body

echo "== 3. Pseudo vide =="
code=$(request POST /api/users "" '{"pseudo":""}')
expect_status "POST /api/users pseudo vide" 400 "$code"

echo "== 4. Créer bob et préparer un service =="
code=$(request POST /api/users "" '{"pseudo":"bob","ville":"Lyon"}')
expect_status "POST /api/users bob" 201 "$code"
bob_id=$(json_field id)

code=$(request PUT "/api/users/${alice_id}/skills" "$alice_id" '[{"nom":"Jardinage","niveau":"expert"}]')
expect_status "PUT skills alice" 200 "$code"

code=$(request POST /api/services "$alice_id" '{"titre":"Taille de haie","description":"Petit jardin","categorie":"Jardinage","duree_minutes":60,"credits":4,"ville":"Lyon"}')
expect_status "POST service jardinage" 201 "$code"
service_id=$(json_field id)
show_body

echo "== 5. Service sans compétence =="
code=$(request POST /api/services "$bob_id" '{"titre":"Aide PC","categorie":"Informatique","duree_minutes":60,"credits":2,"ville":"Lyon"}')
expect_status "POST service sans skill" 400 "$code"

echo "== 6. Échange sur son propre service =="
code=$(request POST /api/exchanges "$alice_id" "{\"service_id\":${service_id}}")
expect_status "POST échange propre service" 400 "$code"

echo "== 7. Demande d échange valide =="
code=$(request POST /api/exchanges "$bob_id" "{\"service_id\":${service_id}}")
expect_status "POST échange bob" 201 "$code"
exchange_id=$(json_field id)
show_body

echo "== 8. Service déjà réservé =="
code=$(request POST /api/users "" '{"pseudo":"charlie","ville":"Lyon"}')
expect_status "POST /api/users charlie" 201 "$code"
charlie_id=$(json_field id)

code=$(request POST /api/exchanges "$charlie_id" "{\"service_id\":${service_id}}")
expect_status "POST échange conflit" 409 "$code"

echo "== 9. Accepter l échange =="
code=$(request PUT "/api/exchanges/${exchange_id}/accept" "$alice_id" "")
expect_status "PUT accept" 200 "$code"
show_body

code=$(request GET "/api/users/${bob_id}" "" "")
expect_status "GET bob après accept" 200 "$code"
bob_balance=$(json_field credit_balance)
echo "Solde bob après accept: ${bob_balance}"

echo "== 10. Noter un échange non terminé =="
code=$(request POST "/api/exchanges/${exchange_id}/review" "$bob_id" '{"note":5,"commentaire":"trop tôt"}')
expect_status "POST review avant complete" 400 "$code"

echo "== 11. Terminer l échange =="
code=$(request PUT "/api/exchanges/${exchange_id}/complete" "$bob_id" "")
expect_status "PUT complete" 200 "$code"

code=$(request GET "/api/users/${alice_id}" "" "")
expect_status "GET alice après complete" 200 "$code"
alice_balance=$(json_field credit_balance)
echo "Solde alice après complete: ${alice_balance}"

echo "== 12. Laisser un avis =="
code=$(request POST "/api/exchanges/${exchange_id}/review" "$bob_id" '{"note":5,"commentaire":"Très bon échange"}')
expect_status "POST review" 201 "$code"
show_body

echo "== 13. Deuxième avis sur le même échange =="
code=$(request POST "/api/exchanges/${exchange_id}/review" "$alice_id" '{"note":4,"commentaire":"Merci"}')
expect_status "POST second review alice" 201 "$code"

code=$(request POST "/api/exchanges/${exchange_id}/review" "$bob_id" '{"note":1,"commentaire":"doublon"}')
expect_status "POST review doublon" 400 "$code"

echo "== 14. Stats alice =="
code=$(request GET "/api/users/${alice_id}/stats" "" "")
expect_status "GET stats alice" 200 "$code"
show_body

echo "== 15. Annulation avec remboursement =="
code=$(request PUT "/api/users/${bob_id}/skills" "$bob_id" '[{"nom":"Cuisine","niveau":"débutant"}]')
expect_status "PUT skills bob" 200 "$code"

code=$(request POST /api/services "$bob_id" '{"titre":"Cours cuisine","categorie":"Cuisine","duree_minutes":60,"credits":3,"ville":"Lyon"}')
expect_status "POST service bob" 201 "$code"
service2_id=$(json_field id)

code=$(request POST /api/exchanges "$alice_id" "{\"service_id\":${service2_id}}")
expect_status "POST échange alice sur bob" 201 "$code"
exchange2_id=$(json_field id)

code=$(request PUT "/api/exchanges/${exchange2_id}/accept" "$bob_id" "")
expect_status "PUT accept exchange2" 200 "$code"

code=$(request PUT "/api/exchanges/${exchange2_id}/cancel" "$alice_id" "")
expect_status "PUT cancel exchange2" 200 "$code"

code=$(request GET "/api/users/${alice_id}" "" "")
expect_status "GET alice après cancel" 200 "$code"
alice_balance_after_cancel=$(json_field credit_balance)
echo "Solde alice après cancel: ${alice_balance_after_cancel}"

echo "== 16. Crédits insuffisants =="
code=$(request PUT "/api/users/${charlie_id}/skills" "$charlie_id" '[{"nom":"Sport","niveau":"expert"}]')
expect_status "PUT skills charlie" 200 "$code"

code=$(request POST /api/services "$charlie_id" '{"titre":"Coaching","categorie":"Sport","duree_minutes":120,"credits":15,"ville":"Lyon"}')
expect_status "POST service cher" 201 "$code"
service3_id=$(json_field id)

code=$(request POST /api/exchanges "$bob_id" "{\"service_id\":${service3_id}}")
expect_status "POST échange crédits insuffisants" 400 "$code"

echo
echo "Demo terminée avec succès."
