package api

import (
	"testing"
	"time"
)

func TestRecetas(t *testing.T) {
	ts, s := newServer(t)
	// 15/12/2026 01:00 UTC es todavía 14/12 en Argentina.
	s.now = func() time.Time { return time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC) }
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")
	admin.do("POST", "/api/users", map[string]string{"username": "marta", "password": "Temporal-456"}, 201)
	p := admin.do("POST", "/api/persons", map[string]any{"name": "Abuela"}, 201)
	base := "/api/persons/" + p["id"].(string) + "/prescriptions"

	rx := admin.do("POST", base, map[string]any{
		"medication": "Losacor", "drug": "Losartán", "presentation": "comp. 50 mg x 30", "dose": "1 comprimido",
		"instructions": "Con el desayuno y la cena", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "chronic": true,
		"alarms": []string{"20:00", "08:00", "08:00"}, "weekdays": []int{1, 2, 3, 4, 5, 6, 7}, "remind_days": 16,
	}, 201)
	if rx["status"] != "vigente" || rx["remind_ref"] != "hasta" || rx["remind_on"] != "2026-12-14" || rx["remind_due"] != true {
		t.Errorf("receta: %v", rx)
	}
	if a := rx["alarms"].([]any); len(a) != 2 || a[0] != "08:00" {
		t.Errorf("alarmas ordenadas y sin repetir: %v", a)
	}
	if len(rx["weekdays"].([]any)) != 0 {
		t.Errorf("los 7 días equivalen a todos los días: %v", rx["weekdays"])
	}

	// Aviso respecto de la fecha «desde» de la próxima receta.
	next := admin.do("POST", base, map[string]any{"drug": "Losartán", "valid_from": "2027-01-01", "valid_to": "2027-01-30", "remind_days": 10, "remind_ref": "desde"}, 201)
	if next["status"] != "futura" || next["remind_on"] != "2026-12-22" || next["remind_due"] != false {
		t.Errorf("receta futura: %v", next)
	}
	admin.do("POST", base, map[string]any{"drug": "Amoxicilina", "valid_from": "2026-10-01", "valid_to": "2026-10-10"}, 201)

	for _, bad := range []map[string]any{
		{"valid_from": "2026-12-01", "valid_to": "2026-12-30"},                                              // sin medicamento ni droga
		{"drug": "x", "valid_from": "2026-12-30", "valid_to": "2026-12-01"},                                 // hasta < desde
		{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "alarms": []string{"25:00"}},    // hora inválida
		{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "weekdays": []int{0}},           // día inválido
		{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "remind_days": 500},             // aviso fuera de rango
		{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "remind_ref": "ayer"},           // referencia inválida
		{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "document_ids": []string{"no"}}, // adjunto ajeno
	} {
		admin.do("POST", base, bad, 400)
	}

	if n := len(admin.list(base)); n != 3 {
		t.Errorf("quiero 3 recetas, hay %d", n)
	}
	ov := admin.do("GET", "/api/persons/"+p["id"].(string)+"/overview", nil, 200)
	if n := len(ov["prescriptions"].([]any)); n != 2 {
		t.Errorf("el resumen muestra solo las no vencidas: %d", n)
	}
	all := admin.list("/api/prescriptions")
	if len(all) != 3 || all[0].(map[string]any)["person_name"] != "Abuela" {
		t.Errorf("todas las recetas: %v", all)
	}

	// Modificar y borrar.
	id := rx["id"].(string)
	upd := admin.do("PUT", base+"/"+id, map[string]any{"medication": "Losacor", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "alarms": []string{"09:30"}}, 200)
	if upd["remind_on"] != "" || len(upd["alarms"].([]any)) != 1 {
		t.Errorf("modificada: %v", upd)
	}

	// Otro usuario no ve ni toca las recetas.
	ma := login(t, ts.URL, "marta", "Temporal-456")
	ma.do("POST", "/api/auth/password", map[string]string{"current": "Temporal-456", "new": "Rosales-clave-99"}, 200)
	ma.do("GET", base, nil, 404)
	ma.do("PUT", base+"/"+id, map[string]any{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30"}, 404)
	ma.do("DELETE", base+"/"+id, nil, 404)
	if len(ma.list("/api/prescriptions")) != 0 {
		t.Error("marta no debería ver recetas ajenas")
	}
	// Ni a través de su propia ficha con el ID de una receta ajena.
	mp := ma.do("POST", "/api/persons", map[string]any{"name": "Marta"}, 201)
	ma.do("DELETE", "/api/persons/"+mp["id"].(string)+"/prescriptions/"+id, nil, 404)

	admin.do("DELETE", base+"/"+id, nil, 204)
	admin.do("DELETE", base+"/"+id, nil, 404)

	// Al borrar la persona se borran sus recetas.
	admin.do("DELETE", "/api/persons/"+p["id"].(string), nil, 204)
	if len(admin.list("/api/prescriptions")) != 0 {
		t.Error("las recetas deberían borrarse con la persona")
	}
}

func TestStockPastillas(t *testing.T) {
	ts, s := newServer(t)
	day := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC) // jueves 10/12 en Argentina
	s.now = func() time.Time { return day }
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")
	p := admin.do("POST", "/api/persons", map[string]any{"name": "Abuela"}, 201)
	base := "/api/persons/" + p["id"].(string) + "/prescriptions"

	// 10 pastillas, 2 por día desde mañana: alcanzan 11 a 15; el 16 ya no hay. Aviso 3 días antes.
	rx := admin.do("POST", base, map[string]any{
		"drug": "Losartán", "valid_from": "2026-12-01", "valid_to": "2027-03-01",
		"pills_stock": 10, "pills_per_day": 2, "stock_alert_days": 3,
	}, 201)
	if rx["stock_date"] != "2026-12-10" || rx["runs_out_on"] != "2026-12-16" || rx["stock_alert_on"] != "2026-12-13" || rx["stock_due"] != false || rx["pills_left"] != 10.0 {
		t.Fatalf("stock: %v", rx)
	}
	// Tres días después quedan 4 y ya corresponde avisar.
	day = day.AddDate(0, 0, 3)
	admin = login(t, ts.URL, "admin", "Raiz-segura-123") // la sesión vence con el reloj adelantado
	list := admin.list(base)
	if x := list[0].(map[string]any); x["pills_left"] != 4.0 || x["stock_due"] != true {
		t.Errorf("a los 3 días: %v", x)
	}
	// Editar otra cosa no reinicia el conteo; una app vieja (sin campos de stock) tampoco lo borra.
	id := rx["id"].(string)
	upd := admin.do("PUT", base+"/"+id, map[string]any{"drug": "Losartán 50", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "pills_stock": 10, "pills_per_day": 2, "stock_alert_days": 3}, 200)
	if upd["stock_date"] != "2026-12-10" {
		t.Errorf("no tenía que cambiar la fecha del conteo: %v", upd)
	}
	old := admin.do("PUT", base+"/"+id, map[string]any{"drug": "Losartán 50", "valid_from": "2026-12-01", "valid_to": "2027-03-01"}, 200)
	if old["pills_stock"] != 10.0 || old["pills_per_day"] != 2.0 {
		t.Errorf("la app vieja borró el stock: %v", old)
	}
	// Compró otra caja: cargar la cantidad nueva reinicia desde hoy.
	re := admin.do("PUT", base+"/"+id, map[string]any{"drug": "Losartán 50", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "pills_stock": 34}, 200)
	if re["stock_date"] != "2026-12-13" || re["stock_due"] != false || re["runs_out_on"] != "2026-12-31" {
		t.Errorf("reposición: %v", re)
	}
	// "Las conté": misma cantidad que la guardada, pero reinicia desde hoy.
	day = day.AddDate(0, 0, 2)
	admin = login(t, ts.URL, "admin", "Raiz-segura-123")
	same := admin.do("PUT", base+"/"+id, map[string]any{"drug": "Losartán 50", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "pills_stock": 34, "stock_counted": true}, 200)
	if same["stock_date"] != "2026-12-15" || same["pills_left"] != 34.0 {
		t.Errorf("recuento con la misma cantidad: %v", same)
	}
	// Solo lunes a viernes: el fin de semana no descuenta.
	wk := admin.do("POST", base, map[string]any{"drug": "Vitamina", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "weekdays": []int{1, 2, 3, 4, 5}, "pills_stock": 3, "pills_per_day": 1}, 201)
	if wk["runs_out_on"] != "2026-12-21" { // desde el mar 15: mié 16, jue 17, vie 18; sáb y dom no cuentan → el lun 21 falta
		t.Errorf("días de semana: %v", wk)
	}
	admin.do("POST", base, map[string]any{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "pills_stock": -1}, 400)
	admin.do("POST", base, map[string]any{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "stock_alert_days": 500}, 400)
}

func TestRetirosYVentaLibre(t *testing.T) {
	ts, s := newServer(t)
	day := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return day }
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")
	p := admin.do("POST", "/api/persons", map[string]any{"name": "Abuela"}, 201)
	base := "/api/persons/" + p["id"].(string) + "/prescriptions"

	// Receta sin retirar; 10 pastillas, 1 por día.
	rx := admin.do("POST", base, map[string]any{"drug": "Losartán", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "remind_days": 5, "pills_stock": 10, "pills_per_day": 1}, 201)
	if rx["kind"] != "receta" || rx["picked_up"] != false || len(rx["pickups"].([]any)) != 0 {
		t.Fatalf("receta nueva: %v", rx)
	}
	id := rx["id"].(string)
	// Se retira con 30 pastillas: se suman a las que quedan hoy.
	k := admin.do("POST", base+"/"+id+"/pickups", map[string]any{"pharmacy": "Farmacia Central", "quantity": "1 caja", "pills": 30, "price": 15000}, 201)
	if k["picked_up"] != true || k["last_pickup"] != "2026-12-10" || k["pills_left"] != 40.0 || k["stock_date"] != "2026-12-10" {
		t.Errorf("retiro: %v", k)
	}
	ks := k["pickups"].([]any)
	if len(ks) != 1 || ks[0].(map[string]any)["pharmacy"] != "Farmacia Central" || ks[0].(map[string]any)["by"] != "admin" {
		t.Errorf("historial: %v", ks)
	}
	// Retiro anterior sin pastillas: el historial queda ordenado del más reciente al más viejo.
	k = admin.do("POST", base+"/"+id+"/pickups", map[string]any{"date": "2026-12-02"}, 201)
	if ks = k["pickups"].([]any); len(ks) != 2 || ks[0].(map[string]any)["date"] != "2026-12-10" || k["pills_left"] != 40.0 {
		t.Errorf("segundo retiro: %v", k)
	}
	// Editar la receta no borra el historial.
	upd := admin.do("PUT", base+"/"+id, map[string]any{"drug": "Losartán 50", "valid_from": "2026-12-01", "valid_to": "2026-12-30"}, 200)
	if len(upd["pickups"].([]any)) != 2 {
		t.Errorf("la edición borró los retiros: %v", upd)
	}
	admin.do("POST", base+"/"+id+"/pickups", map[string]any{"date": "2026-12-11"}, 400) // futura
	admin.do("POST", base+"/"+id+"/pickups", map[string]any{"pills": -1}, 400)
	admin.do("POST", base+"/"+id+"/pickups", map[string]any{"farmacia": "x"}, 400) // campo desconocido
	kid := ks[1].(map[string]any)["id"].(string)
	del := admin.do("DELETE", base+"/"+id+"/pickups/"+kid, nil, 200)
	if len(del["pickups"].([]any)) != 1 {
		t.Errorf("borrar retiro: %v", del)
	}
	admin.do("DELETE", base+"/"+id+"/pickups/"+kid, nil, 404)

	// Venta libre: sin vigencia ni aviso de receta, con stock y aviso para comprar.
	otc := admin.do("POST", base, map[string]any{"kind": "venta_libre", "medication": "Aspirinetas", "dose": "1 comprimido",
		"remind_days": 10, "pills_stock": 6, "pills_per_day": 1, "stock_alert_days": 3}, 201)
	if otc["kind"] != "venta_libre" || otc["status"] != "vigente" || otc["remind_on"] != "" || otc["remind_days"] != 0.0 ||
		otc["runs_out_on"] != "2026-12-17" || otc["stock_alert_on"] != "2026-12-14" {
		t.Fatalf("venta libre: %v", otc)
	}
	day = day.AddDate(0, 0, 4)
	admin = login(t, ts.URL, "admin", "Raiz-segura-123")
	oid := otc["id"].(string)
	var got map[string]any
	for _, x := range admin.list(base) {
		if m := x.(map[string]any); m["id"] == oid {
			got = m
		}
	}
	if got["stock_due"] != true || got["pills_left"] != 2.0 {
		t.Errorf("aviso para comprar: %v", got)
	}
	// Una app vieja (sin "kind") no la convierte en receta.
	old := admin.do("PUT", base+"/"+oid, map[string]any{"medication": "Aspirinetas", "valid_from": "", "valid_to": ""}, 200)
	if old["kind"] != "venta_libre" {
		t.Errorf("la app vieja cambió el tipo: %v", old)
	}
	// Suspendida: sin avisos y fuera del resumen.
	sus := admin.do("PUT", base+"/"+oid, map[string]any{"medication": "Aspirinetas", "suspended": true, "pills_per_day": 1, "stock_alert_days": 3}, 200)
	if sus["status"] != "suspendida" || sus["stock_due"] != false {
		t.Errorf("suspendida: %v", sus)
	}
	ov := admin.do("GET", "/api/persons/"+p["id"].(string)+"/overview", nil, 200)
	if n := len(ov["prescriptions"].([]any)); n != 1 {
		t.Errorf("el resumen no muestra las suspendidas: %d", n)
	}
	admin.do("POST", base, map[string]any{"kind": "homeopatia", "drug": "x"}, 400)
	admin.do("POST", base, map[string]any{"drug": "x"}, 400) // receta sin vigencia
	admin.do("POST", base, map[string]any{"kind": "venta_libre", "drug": "x", "valid_from": "2026-12-10", "valid_to": "2026-12-01"}, 400)
}

func TestTomas(t *testing.T) {
	ts, s := newServer(t)
	day := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC) // jueves 10/12, 12:00 en Argentina
	s.now = func() time.Time { return day }
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")
	p := admin.do("POST", "/api/persons", map[string]any{"name": "Abuela"}, 201)
	base := "/api/persons/" + p["id"].(string) + "/prescriptions"

	// 20 pastillas contadas el 10/12 al mediodía, 1 a las 08:00 y 1 a las 20:00.
	rx := admin.do("POST", base, map[string]any{
		"drug": "Losartán", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "alarms": []string{"20:00", "08:00"},
		"pills_stock": 20, "pills_per_day": 2, "stock_alert_days": 3,
	}, 201)
	id := rx["id"].(string)
	// Domingo 13 al mediodía, sin marcar nada: se descontaron solas las del 10 a la noche, 11, 12 y
	// la del 13 a la mañana (6).
	day = time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	admin = login(t, ts.URL, "admin", "Raiz-segura-123")
	get := func() map[string]any {
		for _, x := range admin.list(base) {
			if m := x.(map[string]any); m["id"] == id {
				return m
			}
		}
		return nil
	}
	dose := func(x map[string]any, i int) map[string]any { return x["doses_today"].([]any)[i].(map[string]any) }
	x := get()
	if x["pills_left"] != 14.0 || dose(x, 0)["auto"] != true || dose(x, 0)["taken"] != false || dose(x, 1)["due"] != false || dose(x, 1)["auto"] != false {
		t.Fatalf("toma automática: %v", x)
	}
	// 14: la de esta noche (13), del 14 al 19 (1), el 20 a la mañana (0): el 20 a la noche ya no hay.
	if x["runs_out_on"] != "2026-12-20" {
		t.Errorf("proyección: %v", x["runs_out_on"])
	}
	admin.do("POST", base+"/"+id+"/intakes", map[string]any{"time": "08:00"}, 409) // ya se descontó sola
	admin.do("POST", base+"/"+id+"/intakes", map[string]any{"time": "13:00"}, 400) // no hay toma
	// Marcarla antes de su horario la descuenta ahora (y no otra vez a las 20).
	tk := admin.do("POST", base+"/"+id+"/intakes", map[string]any{"time": "20:00"}, 201)
	if tk["pills_left"] != 13.0 || dose(tk, 1)["taken"] != true || dose(tk, 1)["by"] != "admin" || tk["runs_out_on"] != "2026-12-20" {
		t.Errorf("marcada a mano: %v", tk)
	}
	admin.do("POST", base+"/"+id+"/intakes", map[string]any{"time": "20:00"}, 409)
	// Deshacer antes del horario: vuelve al stock.
	iid := dose(tk, 1)["intake_id"].(string)
	un := admin.do("DELETE", base+"/"+id+"/intakes/"+iid, nil, 200)
	if un["pills_left"] != 14.0 || dose(un, 1)["taken"] != false {
		t.Errorf("deshacer: %v", un)
	}
	tk = admin.do("POST", base+"/"+id+"/intakes", map[string]any{"time": "20:00"}, 201)
	iid = dose(tk, 1)["intake_id"].(string)
	// Al día siguiente al mediodía: la de las 20 del 13 no se descuenta dos veces; la del 14 a la mañana sí.
	day = day.AddDate(0, 0, 1)
	admin = login(t, ts.URL, "admin", "Raiz-segura-123")
	if x = get(); x["pills_left"] != 12.0 {
		t.Errorf("día siguiente: %v", x["pills_left"])
	}
	admin.do("DELETE", base+"/"+id+"/intakes/"+iid, nil, 409) // ya pasó el horario

	// Sin horarios: la toma del día se da por hecha desde temprano.
	free := admin.do("POST", base, map[string]any{"kind": "venta_libre", "medication": "Vitamina D", "pills_stock": 10, "pills_per_day": 1}, 201)
	if dose(free, 0)["auto"] != true {
		t.Errorf("sin horarios: %v", free)
	}
	// Suspendida: hoy no hay tomas.
	sus := admin.do("PUT", base+"/"+free["id"].(string), map[string]any{"medication": "Vitamina D", "suspended": true}, 200)
	if len(sus["doses_today"].([]any)) != 0 {
		t.Errorf("suspendida: %v", sus)
	}

	// Reiniciar retiros: borra el historial y vuelve a quedar pendiente; el stock no cambia.
	admin.do("POST", base+"/"+id+"/pickups", map[string]any{"pharmacy": "Central", "pills": 10}, 201)
	re := admin.do("DELETE", base+"/"+id+"/pickups", nil, 200)
	if re["picked_up"] != false || len(re["pickups"].([]any)) != 0 || re["pills_left"] != 22.0 {
		t.Errorf("reiniciar retiros: %v", re)
	}
}

// Horarios con cantidades distintas (½ a la mañana, 1 a la noche) y alarma solo en uno.
func TestHorariosMediaYEntera(t *testing.T) {
	ts, s := newServer(t)
	day := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC) // 10/12 12:00 en Argentina
	s.now = func() time.Time { return day }
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")
	p := admin.do("POST", "/api/persons", map[string]any{"name": "Abuela"}, 201)
	base := "/api/persons/" + p["id"].(string) + "/prescriptions"

	rx := admin.do("POST", base, map[string]any{
		"drug": "Carvedilol", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "pills_stock": 10, "pills_per_day": 99,
		"schedule": []map[string]any{{"time": "21:00", "pills": 1, "alarm": false}, {"time": "08:00", "pills": 0.5, "alarm": true}},
	}, 201)
	if rx["pills_per_day"] != 1.5 {
		t.Errorf("por día = suma de las tomas: %v", rx["pills_per_day"])
	}
	if a := rx["alarms"].([]any); len(a) != 1 || a[0] != "08:00" {
		t.Errorf("alarmas solo de los horarios con alarma: %v", a)
	}
	sc := rx["schedule"].([]any)
	if len(sc) != 2 || sc[0].(map[string]any)["time"] != "08:00" || sc[0].(map[string]any)["pills"] != 0.5 {
		t.Errorf("horarios ordenados: %v", sc)
	}
	d := rx["doses_today"].([]any)
	if len(d) != 2 || d[0].(map[string]any)["pills"] != 0.5 || d[1].(map[string]any)["pills"] != 1.0 {
		t.Errorf("tomas de hoy: %v", d)
	}
	// 10 contadas el 10 al mediodía: 10 noche (1) → 9; luego 1,5 por día: 11..15 → 1,5; 16 mañana → 1; 16 noche → 0.
	if rx["runs_out_on"] != "2026-12-17" {
		t.Errorf("proyección: %v", rx["runs_out_on"])
	}
	id := rx["id"].(string)
	tk := admin.do("POST", base+"/"+id+"/intakes", map[string]any{"time": "21:00"}, 201)
	if tk["pills_left"] != 9.0 {
		t.Errorf("«Tomé» descuenta 1: %v", tk["pills_left"])
	}

	// Una app vieja que guarda sin schedule y sin cambiar alarmas ni pastillas por día lo conserva.
	old := admin.do("PUT", base+"/"+id, map[string]any{"drug": "Carvedilol", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "alarms": []string{"08:00"}, "pills_per_day": 1.5}, 200)
	if len(old["schedule"].([]any)) != 2 {
		t.Errorf("schedule conservado: %v", old["schedule"])
	}
	// Si cambia las alarmas, vuelve a repartir en partes iguales.
	old = admin.do("PUT", base+"/"+id, map[string]any{"drug": "Carvedilol", "valid_from": "2026-12-01", "valid_to": "2027-03-01", "alarms": []string{"08:00", "20:00"}, "pills_per_day": 2}, 200)
	if sc := old["schedule"].([]any); len(sc) != 2 || sc[1].(map[string]any)["time"] != "20:00" || sc[1].(map[string]any)["pills"] != 1.0 || sc[1].(map[string]any)["alarm"] != true {
		t.Errorf("schedule derivado de las alarmas: %v", old["schedule"])
	}

	for _, bad := range [][]map[string]any{
		{{"time": "8:00", "pills": 1}},
		{{"time": "08:00", "pills": -1}},
		{{"time": "08:00", "pills": 1}, {"time": "08:00", "pills": 0.5}},
	} {
		admin.do("POST", base, map[string]any{"drug": "x", "valid_from": "2026-12-01", "valid_to": "2026-12-30", "schedule": bad}, 400)
	}
}

func TestTratamientoYRenovacionCronica(t *testing.T) {
	ts, s := newServer(t)
	s.now = func() time.Time { return time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC) }
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")
	p := admin.do("POST", "/api/persons", map[string]any{"name": "Abuela"}, 201)
	base := "/api/persons/" + p["id"].(string) + "/prescriptions"

	// Rango de fechas de tratamiento (10 días inclusivos).
	rx := admin.do("POST", base, map[string]any{
		"medication": "Losacor", "drug": "Losartán",
		"valid_from": "2026-12-01", "valid_to": "2026-12-30",
		"treatment_from": "2026-12-10", "treatment_to": "2026-12-19",
		"chronic": true,
		"schedule": []map[string]any{
			{"time": "08:00", "pills": 0.5, "alarm": true},
			{"time": "20:00", "pills": 0.5, "alarm": true},
		},
	}, 201)
	if rx["treatment_days"] != 10.0 {
		t.Errorf("esperaba 10 días de tratamiento: %v", rx["treatment_days"])
	}
	if rx["needs_renewal"] != true || rx["has_next_rx"] != false {
		t.Errorf("crónica sin receta posterior debería alertar: %v", rx)
	}

	// Rango inválido (fin < inicio).
	admin.do("POST", base, map[string]any{
		"drug": "X", "valid_from": "2026-12-01", "valid_to": "2026-12-30",
		"treatment_from": "2026-12-20", "treatment_to": "2026-12-10",
	}, 400)

	// Si se retira sin receta posterior, sigue marcando needs_renewal.
	id := rx["id"].(string)
	picked := admin.do("POST", base+"/"+id+"/pickups", map[string]any{"date": "2026-12-10", "quantity": "1 caja", "pills": 30}, 201)
	if picked["needs_renewal"] != true || picked["has_next_rx"] != false {
		t.Errorf("retirada sin receta posterior debería seguir alertando: %v", picked)
	}

	// Al cargar una receta posterior para la misma droga/medicamento, ya no alerta.
	admin.do("POST", base, map[string]any{
		"medication": "losacor", "valid_from": "2026-12-31", "valid_to": "2027-01-29", "chronic": true,
	}, 201)
	list := admin.list(base)
	for _, raw := range list {
		m := raw.(map[string]any)
		if m["id"] == id {
			if m["has_next_rx"] != true || m["needs_renewal"] != false {
				t.Errorf("con receta posterior no debería alertar: %v", m)
			}
		}
	}
}
