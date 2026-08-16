package service

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"ocean-buoy-drift/internal/model"
	"ocean-buoy-drift/internal/store"
)

// Clock 时钟接口，便于测试注入
type Clock interface {
	Now() time.Time
}

// RealClock 真实时钟
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now()
}

// Service 业务服务
type Service struct {
	store *store.MemoryStore
	clock Clock
	mu    sync.Mutex
	seq   uint64
}

// NewService 创建服务
func NewService(s *store.MemoryStore, c Clock) *Service {
	return &Service{store: s, clock: c}
}

// RegisterBuoy 登记浮标
func (s *Service) RegisterBuoy(id, name string, lat, lon float64) (*model.Buoy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &model.Buoy{
		ID:        id,
		Name:      name,
		Latitude:  lat,
		Longitude: lon,
	}
	if err := s.store.CreateBuoy(b); err != nil {
		return nil, err
	}
	return b, nil
}

// RegisterSensor 登记传感器
func (s *Service) RegisterSensor(id, buoyID, rng, unit string, threshold float64) (*model.Sensor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 检查浮标是否存在
	if _, err := s.store.GetBuoy(buoyID); err != nil {
		return nil, err
	}
	sensor := &model.Sensor{
		ID:        id,
		BuoyID:    buoyID,
		Range:     rng,
		Unit:      unit,
		Threshold: threshold,
	}
	if err := s.store.CreateSensor(sensor); err != nil {
		return nil, err
	}
	return sensor, nil
}

// AddReferenceMeasurement 录入参考测量
func (s *Service) AddReferenceMeasurement(sensorID string, value float64, measuredAt time.Time) (*model.ReferenceMeasurement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.store.GetSensor(sensorID); err != nil {
		return nil, err
	}
	ref := &model.ReferenceMeasurement{
		ID:         s.nextID("ref"),
		SensorID:   sensorID,
		Value:      value,
		MeasuredAt: measuredAt,
	}
	if err := s.store.CreateReferenceMeasurement(ref); err != nil {
		return nil, err
	}
	// 如果传感器当前是待校准状态，录入新参考测量可视为校准？这里由显式校准端点处理，而不自动恢复，保持语义清晰。
	return ref, nil
}

// AddFieldMeasurement 录入现场测量
func (s *Service) AddFieldMeasurement(sensorID string, value float64, measuredAt time.Time) (*model.FieldMeasurement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sensor, err := s.store.GetSensor(sensorID)
	if err != nil {
		return nil, err
	}
	// 获取最新参考测量
	ref, err := s.store.GetLatestReferenceForSensor(sensorID)
	if err != nil {
		if errors.Is(err, store.ErrReferenceNotFound) {
			return nil, errors.New("传感器无参考测量，请先录入参考测量")
		}
		return nil, err
	}
	// 时间校验：现场时间不能早于参考时间
	if measuredAt.Before(ref.MeasuredAt) {
		return nil, errors.New("现场时间不能早于参考时间")
	}
	// 计算漂移
	drift := math.Abs(value - ref.Value)
	exceeds := drift > sensor.Threshold
	fm := &model.FieldMeasurement{
		ID:               s.nextID("fm"),
		SensorID:         sensorID,
		Value:            value,
		MeasuredAt:       measuredAt,
		ReferenceID:      ref.ID,
		Drift:            drift,
		ExceedsThreshold: exceeds,
		Reviewed:         false,
	}
	if err := s.store.CreateFieldMeasurement(fm); err != nil {
		return nil, err
	}
	if exceeds && sensor.Status == model.SensorStatusNormal {
		sensor.Status = model.SensorStatusPendingCalibration
		if err := s.store.UpdateSensor(sensor); err != nil {
			return nil, err
		}
	}
	return fm, nil
}

// ReviewFieldMeasurement 复核现场测量
func (s *Service) ReviewFieldMeasurement(fieldMeasurementID, reviewer string) (*model.FieldMeasurement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fm, err := s.store.GetFieldMeasurement(fieldMeasurementID)
	if err != nil {
		return nil, err
	}
	if fm.Reviewed {
		return nil, store.ErrFieldAlreadyReviewed
	}
	fm.Reviewed = true
	fm.Review = &model.Review{
		Reviewer:   reviewer,
		ReviewedAt: s.clock.Now(),
	}
	if err := s.store.UpdateFieldMeasurement(fm); err != nil {
		return nil, err
	}
	return fm, nil
}

// CalibrateSensor 校准传感器
func (s *Service) CalibrateSensor(sensorID string) (*model.Sensor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sensor, err := s.store.GetSensor(sensorID)
	if err != nil {
		return nil, err
	}
	if sensor.Status != model.SensorStatusPendingCalibration {
		return nil, store.ErrSensorAlreadyCalibrated
	}
	now := s.clock.Now()
	sensor.Status = model.SensorStatusNormal
	sensor.LastCalibratedAt = &now
	if err := s.store.UpdateSensor(sensor); err != nil {
		return nil, err
	}
	return sensor, nil
}

// ListPendingSensorsByThreshold 按阈值查询待校准传感器
func (s *Service) ListPendingSensorsByThreshold(threshold float64) ([]model.Sensor, error) {
	pending := s.store.ListPendingSensors()
	result := make([]model.Sensor, 0)
	for _, sensor := range pending {
		// 获取该传感器最新现场测量，检查漂移是否大于给定阈值
		latestFM, err := s.store.GetLatestFieldMeasurementForSensor(sensor.ID)
		if err != nil {
			// 可能没有现场测量？理论上待校准状态一定有超限现场测量，但如果数据异常跳过
			continue
		}
		// 漂移须大于给定查询阈值（即漂移已达到/超过该查询阈值），方向须与阈值含义一致
		if latestFM.ExceedsThreshold && latestFM.Drift > threshold {
			result = append(result, *sensor)
		}
	}
	return result, nil
}

func (s *Service) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, s.clock.Now().UnixNano(), s.seq)
}
