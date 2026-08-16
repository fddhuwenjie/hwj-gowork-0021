package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ocean-buoy-drift/internal/service"
	"ocean-buoy-drift/internal/store"
)

func setupHandler(t *testing.T) *Handler {
	t.Helper()
	memStore := store.NewMemoryStore()
	clock := service.RealClock{}
	svc := service.NewService(memStore, clock)
	// 预先登记浮标和传感器
	_, _ = svc.RegisterBuoy("b1", "测试浮标", 0, 0)
	_, _ = svc.RegisterSensor("s1", "b1", "0-35", "°C", 0.5)
	return NewHandler(svc)
}

func TestRegisterBuoyAPI(t *testing.T) {
	h := setupHandler(t)
	body := []byte(`{"id":"b2","name":"新浮标","latitude":1.0,"longitude":2.0}`)
	req := httptest.NewRequest(http.MethodPost, "/buoys", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["id"] != "b2" {
		t.Errorf("unexpected response: %v", resp)
	}
}

func TestAddFieldMeasurementAPI(t *testing.T) {
	h := setupHandler(t)
	// 添加参考测量
	refBody := []byte(`{"value":20.0,"time":"2025-01-01T00:00:00Z"}`)
	req := httptest.NewRequest(http.MethodPost, "/sensors/s1/reference-measurements", bytes.NewReader(refBody))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("add reference failed: %d", w.Code)
	}
	// 添加现场测量
	fmBody := []byte(`{"value":20.6,"time":"2025-01-02T00:00:00Z"}`)
	req = httptest.NewRequest(http.MethodPost, "/sensors/s1/field-measurements", bytes.NewReader(fmBody))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("add field failed: %d", w.Code)
	}
	var fm map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &fm)
	if fm["exceeds_threshold"] != true {
		t.Errorf("expected exceeds_threshold true, got %v", fm["exceeds_threshold"])
	}
}

func TestReviewDuplicateAPI(t *testing.T) {
	h := setupHandler(t)
	// 添加参考、现场测量
	_ = addReference(t, h, "s1", 20.0, time.Date(2025,1,1,0,0,0,0,time.UTC))
	fmID := addFieldMeasurement(t, h, "s1", 21.0, time.Date(2025,1,2,0,0,0,0,time.UTC))
	// 第一次复核
	reviewBody := []byte(`{"reviewer":"张三"}`)
	req := httptest.NewRequest(http.MethodPost, "/field-measurements/"+fmID+"/review", bytes.NewReader(reviewBody))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("review failed: %d, body: %s", w.Code, w.Body.String())
	}
	// 第二次复核
	req = httptest.NewRequest(http.MethodPost, "/field-measurements/"+fmID+"/review", bytes.NewReader(reviewBody))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", w.Code)
	}
}

func TestCalibrateAPI(t *testing.T) {
	h := setupHandler(t)
	_ = addReference(t, h, "s1", 20.0, time.Date(2025,1,1,0,0,0,0,time.UTC))
	_ = addFieldMeasurement(t, h, "s1", 21.0, time.Date(2025,1,2,0,0,0,0,time.UTC))
	req := httptest.NewRequest(http.MethodPost, "/sensors/s1/calibrate", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("calibrate failed: %d, body: %s", w.Code, w.Body.String())
	}
	var sensor map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &sensor)
	if sensor["status"] != "normal" {
		t.Errorf("expected status normal, got %v", sensor["status"])
	}
}

// 辅助函数
func addReference(t *testing.T, h *Handler, sensorID string, value float64, at time.Time) string {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"value": value,
		"time":  at.Format(time.RFC3339),
	})
	req := httptest.NewRequest(http.MethodPost, "/sensors/"+sensorID+"/reference-measurements", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("addReference failed: %d, body: %s", w.Code, w.Body.String())
	}
	var ref struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &ref)
	return ref.ID
}

func addFieldMeasurement(t *testing.T, h *Handler, sensorID string, value float64, at time.Time) string {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"value": value,
		"time":  at.Format(time.RFC3339),
	})
	req := httptest.NewRequest(http.MethodPost, "/sensors/"+sensorID+"/field-measurements", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("addFieldMeasurement failed: %d, body: %s", w.Code, w.Body.String())
	}
	var fm struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &fm)
	return fm.ID
}
