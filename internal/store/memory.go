package store

import (
	"errors"
	"sync"
	"time"

	"ocean-buoy-drift/internal/model"
)

var (
	ErrBuoyNotFound             = errors.New("浮标不存在")
	ErrSensorNotFound           = errors.New("传感器不存在")
	ErrReferenceNotFound        = errors.New("参考测量不存在")
	ErrFieldMeasurementNotFound = errors.New("现场测量不存在")
	ErrFieldAlreadyReviewed     = errors.New("现场测量已复核")
	ErrSensorAlreadyCalibrated  = errors.New("传感器已校准")
)

// MemoryStore 内存存储实现
type MemoryStore struct {
	mu                sync.RWMutex
	buoys             map[string]*model.Buoy
	sensors           map[string]*model.Sensor
	references        map[string]*model.ReferenceMeasurement
	fieldMeasurements map[string]*model.FieldMeasurement
}

// NewMemoryStore 创建内存存储
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		buoys:             make(map[string]*model.Buoy),
		sensors:           make(map[string]*model.Sensor),
		references:        make(map[string]*model.ReferenceMeasurement),
		fieldMeasurements: make(map[string]*model.FieldMeasurement),
	}
}

// CreateBuoy 登记浮标
func (s *MemoryStore) CreateBuoy(b *model.Buoy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.buoys[b.ID]; exists {
		return errors.New("浮标ID已存在")
	}
	s.buoys[b.ID] = cloneBuoy(b)
	return nil
}

// GetBuoy 获取浮标
func (s *MemoryStore) GetBuoy(id string) (*model.Buoy, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.buoys[id]
	if !ok {
		return nil, ErrBuoyNotFound
	}
	return cloneBuoy(b), nil
}

// CreateSensor 登记传感器
func (s *MemoryStore) CreateSensor(sensor *model.Sensor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.sensors[sensor.ID]; exists {
		return errors.New("传感器ID已存在")
	}
	if _, ok := s.buoys[sensor.BuoyID]; !ok {
		return ErrBuoyNotFound
	}
	sensor.Status = model.SensorStatusNormal
	s.sensors[sensor.ID] = cloneSensor(sensor)
	return nil
}

// GetSensor 获取传感器
func (s *MemoryStore) GetSensor(id string) (*model.Sensor, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sensor, ok := s.sensors[id]
	if !ok {
		return nil, ErrSensorNotFound
	}
	return cloneSensor(sensor), nil
}

// UpdateSensor 更新传感器（内部使用）
func (s *MemoryStore) UpdateSensor(sensor *model.Sensor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sensors[sensor.ID]; !ok {
		return ErrSensorNotFound
	}
	s.sensors[sensor.ID] = cloneSensor(sensor)
	return nil
}

// CreateReferenceMeasurement 新增参考测量
func (s *MemoryStore) CreateReferenceMeasurement(ref *model.ReferenceMeasurement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sensors[ref.SensorID]; !ok {
		return ErrSensorNotFound
	}
	s.references[ref.ID] = cloneReference(ref)
	return nil
}

// GetLatestReferenceForSensor 获取传感器最新参考测量
func (s *MemoryStore) GetLatestReferenceForSensor(sensorID string) (*model.ReferenceMeasurement, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest *model.ReferenceMeasurement
	for _, ref := range s.references {
		if ref.SensorID == sensorID {
			if latest == nil || ref.MeasuredAt.After(latest.MeasuredAt) {
				latest = ref
			}
		}
	}
	if latest == nil {
		return nil, ErrReferenceNotFound
	}
	return cloneReference(latest), nil
}

// CreateFieldMeasurement 新增现场测量
func (s *MemoryStore) CreateFieldMeasurement(fm *model.FieldMeasurement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sensors[fm.SensorID]; !ok {
		return ErrSensorNotFound
	}
	s.fieldMeasurements[fm.ID] = cloneFieldMeasurement(fm)
	return nil
}

// GetFieldMeasurement 获取现场测量
func (s *MemoryStore) GetFieldMeasurement(id string) (*model.FieldMeasurement, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fm, ok := s.fieldMeasurements[id]
	if !ok {
		return nil, ErrFieldMeasurementNotFound
	}
	return cloneFieldMeasurement(fm), nil
}

// UpdateFieldMeasurement 更新现场测量
func (s *MemoryStore) UpdateFieldMeasurement(fm *model.FieldMeasurement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.fieldMeasurements[fm.ID]; !ok {
		return ErrFieldMeasurementNotFound
	}
	s.fieldMeasurements[fm.ID] = cloneFieldMeasurement(fm)
	return nil
}

// ListPendingSensors 列出待校准传感器
func (s *MemoryStore) ListPendingSensors() []*model.Sensor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*model.Sensor, 0)
	for _, sensor := range s.sensors {
		if sensor.Status == model.SensorStatusPendingCalibration {
			result = append(result, cloneSensor(sensor))
		}
	}
	return result
}

// ListFieldMeasurementsBySensor 获取传感器的现场测量列表（用于查询漂移）
func (s *MemoryStore) ListFieldMeasurementsBySensor(sensorID string) []*model.FieldMeasurement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*model.FieldMeasurement, 0)
	for _, fm := range s.fieldMeasurements {
		if fm.SensorID == sensorID {
			result = append(result, cloneFieldMeasurement(fm))
		}
	}
	return result
}

// GetLatestFieldMeasurementForSensor 获取传感器最新现场测量（用于查询漂移）
func (s *MemoryStore) GetLatestFieldMeasurementForSensor(sensorID string) (*model.FieldMeasurement, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest *model.FieldMeasurement
	for _, fm := range s.fieldMeasurements {
		if fm.SensorID == sensorID {
			if latest == nil || fm.MeasuredAt.After(latest.MeasuredAt) {
				latest = fm
			}
		}
	}
	if latest == nil {
		return nil, ErrFieldMeasurementNotFound
	}
	return cloneFieldMeasurement(latest), nil
}

func cloneBuoy(value *model.Buoy) *model.Buoy {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneSensor(value *model.Sensor) *model.Sensor {
	if value == nil {
		return nil
	}
	copyValue := *value
	if value.LastCalibratedAt != nil {
		calibratedAt := *value.LastCalibratedAt
		copyValue.LastCalibratedAt = &calibratedAt
	}
	return &copyValue
}

func cloneReference(value *model.ReferenceMeasurement) *model.ReferenceMeasurement {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneFieldMeasurement(value *model.FieldMeasurement) *model.FieldMeasurement {
	if value == nil {
		return nil
	}
	copyValue := *value
	if value.Review != nil {
		review := *value.Review
		copyValue.Review = &review
	}
	return &copyValue
}

// Now 返回当前时间（用于测试可注入，存储中不涉及时间，但保留以便未来扩展）
func (s *MemoryStore) Now() time.Time {
	return time.Now()
}
