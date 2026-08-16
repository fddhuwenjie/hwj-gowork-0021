package store

import (
	"testing"
	"time"

	"ocean-buoy-drift/internal/model"
)

func TestMemoryStore_CreateBuoy(t *testing.T) {
	s := NewMemoryStore()
	b := &model.Buoy{ID: "b1", Name: "测试浮标"}
	if err := s.CreateBuoy(b); err != nil {
		t.Fatalf("CreateBuoy failed: %v", err)
	}
	if _, err := s.GetBuoy("b1"); err != nil {
		t.Fatalf("GetBuoy failed: %v", err)
	}
}

func TestMemoryStore_CreateSensor(t *testing.T) {
	s := NewMemoryStore()
	_ = s.CreateBuoy(&model.Buoy{ID: "b1", Name: "测试浮标"})
	sensor := &model.Sensor{
		ID:        "s1",
		BuoyID:    "b1",
		Range:     "0-35",
		Unit:      "°C",
		Threshold: 0.5,
	}
	if err := s.CreateSensor(sensor); err != nil {
		t.Fatalf("CreateSensor failed: %v", err)
	}
	got, err := s.GetSensor("s1")
	if err != nil {
		t.Fatalf("GetSensor failed: %v", err)
	}
	if got.Status != model.SensorStatusNormal {
		t.Errorf("expected status normal, got %s", got.Status)
	}
}

func TestMemoryStore_LatestReference(t *testing.T) {
	s := NewMemoryStore()
	_ = s.CreateBuoy(&model.Buoy{ID: "b1"})
	_ = s.CreateSensor(&model.Sensor{ID: "s1", BuoyID: "b1", Threshold: 0.5})
	ref1 := &model.ReferenceMeasurement{ID: "r1", SensorID: "s1", Value: 20, MeasuredAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	ref2 := &model.ReferenceMeasurement{ID: "r2", SensorID: "s1", Value: 21, MeasuredAt: time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)}
	_ = s.CreateReferenceMeasurement(ref1)
	_ = s.CreateReferenceMeasurement(ref2)
	latest, err := s.GetLatestReferenceForSensor("s1")
	if err != nil {
		t.Fatalf("GetLatestReferenceForSensor failed: %v", err)
	}
	if latest.ID != "r2" {
		t.Errorf("expected r2, got %s", latest.ID)
	}
}
