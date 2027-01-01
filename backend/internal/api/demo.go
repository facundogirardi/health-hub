package api

import (
	"context"
	"fmt"

	"github.com/facundogirardi/health-hub/internal/model"
)

// DemoUsername y DemoPassword se usan únicamente cuando DEMO=true (instancia pública con datos ficticios).
const (
	DemoUsername = "demo"
	DemoPassword = "Invitado-2026-Libre!"
)

// SeedDemo crea un usuario demo y datos familiares ficticios si la base está vacía.
func (s *Server) SeedDemo(ctx context.Context) error {
	n, err := s.store.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	u, err := s.newUser(ctx, DemoUsername, "Invitado Demo", DemoPassword, model.RoleMember, false)
	if err != nil {
		return fmt.Errorf("creando usuario demo: %w", err)
	}
	now := s.now().UTC()
	p1, err := s.store.CreatePerson(ctx, model.Person{
		Name:      "Ana Demo",
		Relation:  "yo",
		BirthDate: "1990-05-14",
		Sex:       "F",
		BloodType: "0+",
		Insurance: "Obra Social Demo",
		HeightCm:  165,
		Allergies: []string{"Polen"},
		Color:     "#2563eb",
		Members:   []string{u.ID},
		OwnerID:   u.ID,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return err
	}
	_, _ = s.store.CreatePerson(ctx, model.Person{
		Name:      "Lucas Demo",
		Relation:  "hijo",
		BirthDate: "2018-09-22",
		Sex:       "M",
		BloodType: "A+",
		Insurance: "Obra Social Demo",
		HeightCm:  124,
		Color:     "#16a34a",
		Members:   []string{u.ID},
		OwnerID:   u.ID,
		CreatedAt: now,
		UpdatedAt: now,
	})
	_, _ = s.store.CreateRecord(ctx, model.Record{
		PersonID:     p1.ID,
		Date:         now.AddDate(0, 0, -14).Format("2006-01-02"),
		Type:         "consulta",
		Title:        "Control clínico anual (demo)",
		Professional: "Dra. López (ficticia)",
		Specialty:    "Clínica Médica",
		Notes:        "Valores normales. Próximo control en 12 meses.",
		CreatedBy:    u.ID,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	_ = s.store.UpsertMetricDays(ctx, []model.MetricDay{
		{
			PersonID: p1.ID,
			Date:     now.AddDate(0, 0, -2).Format("2006-01-02"),
			Key:      model.MetricKey(p1.ID, now.AddDate(0, 0, -2).Format("2006-01-02")),
			Values:   map[string]float64{"weight_kg": 62.4, "systolic": 118, "diastolic": 76, "steps": 8420},
			Sources:  map[string]string{"weight_kg": "demo", "systolic": "demo", "diastolic": "demo", "steps": "demo"},
		},
		{
			PersonID: p1.ID,
			Date:     now.Format("2006-01-02"),
			Key:      model.MetricKey(p1.ID, now.Format("2006-01-02")),
			Values:   map[string]float64{"weight_kg": 62.1, "systolic": 116, "diastolic": 74, "steps": 9100},
			Sources:  map[string]string{"weight_kg": "demo", "systolic": "demo", "diastolic": "demo", "steps": "demo"},
		},
	})
	s.log.Info("datos de demo cargados", "username", DemoUsername)
	return nil
}
