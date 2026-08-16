package model

import "time"

// SensorStatus 表示传感器状态
type SensorStatus string

const (
	SensorStatusNormal             SensorStatus = "normal"
	SensorStatusPendingCalibration SensorStatus = "pending_calibration"
)

// Buoy 浮标
type Buoy struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Sensor 传感器
type Sensor struct {
	ID               string       `json:"id"`
	BuoyID           string       `json:"buoy_id"`
	Range            string       `json:"range"`
	Unit             string       `json:"unit"`
	Threshold        float64      `json:"threshold"`
	Status           SensorStatus `json:"status"`
	LastCalibratedAt *time.Time   `json:"last_calibrated_at,omitempty"`
}

// ReferenceMeasurement 参考测量
type ReferenceMeasurement struct {
	ID        string    `json:"id"`
	SensorID  string    `json:"sensor_id"`
	Value     float64   `json:"value"`
	MeasuredAt time.Time `json:"measured_at"`
}

// FieldMeasurement 现场测量
type FieldMeasurement struct {
	ID               string     `json:"id"`
	SensorID         string     `json:"sensor_id"`
	Value            float64    `json:"value"`
	MeasuredAt       time.Time  `json:"measured_at"`
	ReferenceID      string     `json:"reference_id"`
	Drift            float64    `json:"drift"`
	ExceedsThreshold bool       `json:"exceeds_threshold"`
	Reviewed         bool       `json:"reviewed"`
	Review           *Review    `json:"review,omitempty"`
}

// Review 复核记录
type Review struct {
	Reviewer   string    `json:"reviewer"`
	ReviewedAt time.Time `json:"reviewed_at"`
}
