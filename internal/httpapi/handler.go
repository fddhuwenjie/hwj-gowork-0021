package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"ocean-buoy-drift/internal/service"
	"ocean-buoy-drift/internal/store"
)

// Handler HTTP处理器
type Handler struct {
	svc *service.Service
}

// NewHandler 创建处理器
func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// ServeHTTP 实现 http.Handler
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/buoys":
		h.registerBuoy(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/sensors":
		h.registerSensor(w, r)
	case r.Method == http.MethodPost && matchPath(r.URL.Path, "/sensors/", "/reference-measurements"):
		h.addReferenceMeasurement(w, r)
	case r.Method == http.MethodPost && matchPath(r.URL.Path, "/sensors/", "/field-measurements"):
		h.addFieldMeasurement(w, r)
	case r.Method == http.MethodPost && matchPath(r.URL.Path, "/field-measurements/", "/review"):
		h.reviewFieldMeasurement(w, r)
	case r.Method == http.MethodPost && matchPath(r.URL.Path, "/sensors/", "/calibrate"):
		h.calibrateSensor(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/sensors/pending":
		h.listPendingSensors(w, r)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

// matchPath 检查路径是否为 prefix + id + suffix
func matchPath(path, prefix, suffix string) bool {
	if len(path) < len(prefix)+len(suffix) {
		return false
	}
	if path[:len(prefix)] != prefix {
		return false
	}
	if path[len(path)-len(suffix):] != suffix {
		return false
	}
	// 中间部分为 ID，不能为空
	idPart := path[len(prefix) : len(path)-len(suffix)]
	return idPart != ""
}

// extractID 提取路径中的 ID（去掉 prefix 和 suffix）
func extractID(path, prefix, suffix string) string {
	return path[len(prefix) : len(path)-len(suffix)]
}

// registerBuoy 登记浮标
func (h *Handler) registerBuoy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	buoy, err := h.svc.RegisterBuoy(req.ID, req.Name, req.Latitude, req.Longitude)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, buoy)
}

// registerSensor 登记传感器
func (h *Handler) registerSensor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string  `json:"id"`
		BuoyID    string  `json:"buoy_id"`
		Range     string  `json:"range"`
		Unit      string  `json:"unit"`
		Threshold float64 `json:"threshold"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	sensor, err := h.svc.RegisterSensor(req.ID, req.BuoyID, req.Range, req.Unit, req.Threshold)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sensor)
}

// addReferenceMeasurement 录入参考测量
func (h *Handler) addReferenceMeasurement(w http.ResponseWriter, r *http.Request) {
	sensorID := extractID(r.URL.Path, "/sensors/", "/reference-measurements")
	var req struct {
		Value      float64 `json:"value"`
		MeasuredAt string  `json:"time"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	measuredAt, err := time.Parse(time.RFC3339, req.MeasuredAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "时间格式必须为RFC3339")
		return
	}
	ref, err := h.svc.AddReferenceMeasurement(sensorID, req.Value, measuredAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ref)
}

// addFieldMeasurement 录入现场测量
func (h *Handler) addFieldMeasurement(w http.ResponseWriter, r *http.Request) {
	sensorID := extractID(r.URL.Path, "/sensors/", "/field-measurements")
	var req struct {
		Value      float64 `json:"value"`
		MeasuredAt string  `json:"time"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	measuredAt, err := time.Parse(time.RFC3339, req.MeasuredAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "时间格式必须为RFC3339")
		return
	}
	fm, err := h.svc.AddFieldMeasurement(sensorID, req.Value, measuredAt)
	if err != nil {
		if errors.Is(err, store.ErrReferenceNotFound) {
			writeError(w, http.StatusPreconditionFailed, err.Error())
		} else {
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, fm)
}

// reviewFieldMeasurement 复核现场测量
func (h *Handler) reviewFieldMeasurement(w http.ResponseWriter, r *http.Request) {
	fmID := extractID(r.URL.Path, "/field-measurements/", "/review")
	var req struct {
		Reviewer string `json:"reviewer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	fm, err := h.svc.ReviewFieldMeasurement(fmID, req.Reviewer)
	if err != nil {
		if errors.Is(err, store.ErrFieldAlreadyReviewed) {
			writeError(w, http.StatusConflict, err.Error())
		} else {
			writeError(w, http.StatusNotFound, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, fm)
}

// calibrateSensor 校准传感器
func (h *Handler) calibrateSensor(w http.ResponseWriter, r *http.Request) {
	sensorID := extractID(r.URL.Path, "/sensors/", "/calibrate")
	sensor, err := h.svc.CalibrateSensor(sensorID)
	if err != nil {
		if errors.Is(err, store.ErrSensorAlreadyCalibrated) {
			writeError(w, http.StatusConflict, err.Error())
		} else {
			writeError(w, http.StatusNotFound, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, sensor)
}

// listPendingSensors 查询待校准传感器
func (h *Handler) listPendingSensors(w http.ResponseWriter, r *http.Request) {
	thresholdStr := r.URL.Query().Get("threshold")
	threshold, err := strconv.ParseFloat(thresholdStr, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "threshold参数必须为数字")
		return
	}
	sensors, err := h.svc.ListPendingSensorsByThreshold(threshold)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sensors)
}

// writeJSON 写JSON响应
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError 写错误响应
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
