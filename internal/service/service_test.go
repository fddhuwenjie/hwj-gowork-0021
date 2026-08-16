package service

import (
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"ocean-buoy-drift/internal/model"
	"ocean-buoy-drift/internal/store"
)

// fixedClock 固定时钟
type fixedClock struct {
	t time.Time
}

func (c fixedClock) Now() time.Time {
	return c.t
}

func setupService(t *testing.T) (*Service, *store.MemoryStore, time.Time) {
	t.Helper()
	memStore := store.NewMemoryStore()
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := fixedClock{t: now}
	svc := NewService(memStore, clock)
	// 登记浮标和传感器
	_, err := svc.RegisterBuoy("b1", "测试浮标", 0, 0)
	if err != nil {
		t.Fatalf("RegisterBuoy failed: %v", err)
	}
	_, err = svc.RegisterSensor("s1", "b1", "0-35", "°C", 0.5)
	if err != nil {
		t.Fatalf("RegisterSensor failed: %v", err)
	}
	return svc, memStore, now
}

func TestAddFieldMeasurement_TimeValidation(t *testing.T) {
	svc, _, _ := setupService(t)
	// 录入参考测量，时间为 2025-01-01 00:00:00
	refTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err := svc.AddReferenceMeasurement("s1", 20.0, refTime)
	if err != nil {
		t.Fatalf("AddReferenceMeasurement failed: %v", err)
	}
	// 现场时间早于参考时间
	earlyTime := refTime.Add(-time.Hour)
	_, err = svc.AddFieldMeasurement("s1", 20.5, earlyTime)
	if err == nil || err.Error() != "现场时间不能早于参考时间" {
		t.Fatalf("expected time validation error, got %v", err)
	}
	// 现场时间等于参考时间，应该允许（不早于）
	_, err = svc.AddFieldMeasurement("s1", 20.5, refTime)
	if err != nil {
		t.Fatalf("AddFieldMeasurement with equal time should succeed: %v", err)
	}
}

func TestAddFieldMeasurement_ThresholdBoundary(t *testing.T) {
	svc, _, _ := setupService(t)
	refTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, _ = svc.AddReferenceMeasurement("s1", 20.0, refTime)

	// 漂移等于阈值 0.5，不应超限
	fm, err := svc.AddFieldMeasurement("s1", 20.5, refTime.Add(time.Hour))
	if err != nil {
		t.Fatalf("AddFieldMeasurement failed: %v", err)
	}
	if fm.ExceedsThreshold {
		t.Errorf("expected not exceeds threshold for drift equal to threshold")
	}
	sensor, _ := svc.store.GetSensor("s1")
	if sensor.Status != model.SensorStatusNormal {
		t.Errorf("expected sensor status normal, got %s", sensor.Status)
	}

	// 漂移超过阈值 0.5001
	fm2, err := svc.AddFieldMeasurement("s1", 20.5001, refTime.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("AddFieldMeasurement failed: %v", err)
	}
	if !fm2.ExceedsThreshold {
		t.Errorf("expected exceeds threshold")
	}
	sensor, _ = svc.store.GetSensor("s1")
	if sensor.Status != model.SensorStatusPendingCalibration {
		t.Errorf("expected sensor status pending_calibration, got %s", sensor.Status)
	}
}

func TestReviewFieldMeasurement_Duplicate(t *testing.T) {
	svc, _, _ := setupService(t)
	refTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, _ = svc.AddReferenceMeasurement("s1", 20.0, refTime)
	fm, _ := svc.AddFieldMeasurement("s1", 21.0, refTime.Add(time.Hour)) // 漂移1.0超限

	// 第一次复核
	reviewedFM, err := svc.ReviewFieldMeasurement(fm.ID, "张三")
	if err != nil {
		t.Fatalf("ReviewFieldMeasurement failed: %v", err)
	}
	if !reviewedFM.Reviewed || reviewedFM.Review.Reviewer != "张三" {
		t.Errorf("review not recorded correctly")
	}

	// 第二次复核应失败
	_, err = svc.ReviewFieldMeasurement(fm.ID, "李四")
	if err == nil || !errors.Is(err, store.ErrFieldAlreadyReviewed) {
		t.Fatalf("expected ErrFieldAlreadyReviewed, got %v", err)
	}
}

// TestReviewFieldMeasurement_PreservesOriginalReviewer 回归测试：
// 首次复核成功后，另一位人员再次复核应被拒绝，且原复核人和时间不得被覆盖。
func TestReviewFieldMeasurement_PreservesOriginalReviewer(t *testing.T) {
	// 使用可推进时钟：第二次复核若错误地成功，会写入更晚的时间，便于断言时间未被覆盖
	clock := &stepClock{t: time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)}
	memStore := store.NewMemoryStore()
	svc := NewService(memStore, clock)
	_, _ = svc.RegisterBuoy("b1", "测试浮标", 0, 0)
	_, _ = svc.RegisterSensor("s1", "b1", "0-35", "°C", 0.5)

	refTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, _ = svc.AddReferenceMeasurement("s1", 20.0, refTime)
	fm, _ := svc.AddFieldMeasurement("s1", 21.0, refTime.Add(time.Hour))

	// 首次复核：张三，应正常保存
	first, err := svc.ReviewFieldMeasurement(fm.ID, "张三")
	if err != nil {
		t.Fatalf("首次复核失败: %v", err)
	}
	if !first.Reviewed || first.Review.Reviewer != "张三" {
		t.Fatalf("首次复核未正确记录: %+v", first.Review)
	}
	originalReviewAt := first.Review.ReviewedAt

	// 推进时钟，使第二次复核若成功会写入不同的时间
	clock.advance(time.Hour)

	// 另一位人员再次复核：应被门禁拒绝
	_, err = svc.ReviewFieldMeasurement(fm.ID, "李四")
	if !errors.Is(err, store.ErrFieldAlreadyReviewed) {
		t.Fatalf("重复复核应返回 ErrFieldAlreadyReviewed，实际: %v", err)
	}

	// 重新读取，确认原复核人和时间未被覆盖
	got, err := svc.store.GetFieldMeasurement(fm.ID)
	if err != nil {
		t.Fatalf("GetFieldMeasurement failed: %v", err)
	}
	if !got.Reviewed {
		t.Fatalf("复核状态应为 true")
	}
	if got.Review.Reviewer != "张三" {
		t.Errorf("原复核人被覆盖，期望 张三，实际 %s", got.Review.Reviewer)
	}
	if !got.Review.ReviewedAt.Equal(originalReviewAt) {
		t.Errorf("原复核时间被覆盖，期望 %v，实际 %v", originalReviewAt, got.Review.ReviewedAt)
	}
}

func TestCalibrateSensor_StateRecovery(t *testing.T) {
	svc, _, _ := setupService(t)
	refTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, _ = svc.AddReferenceMeasurement("s1", 20.0, refTime)
	// 现场测量导致超限
	fm, _ := svc.AddFieldMeasurement("s1", 21.0, refTime.Add(time.Hour))
	_ = fm
	sensor, _ := svc.store.GetSensor("s1")
	if sensor.Status != model.SensorStatusPendingCalibration {
		t.Fatalf("sensor should be pending_calibration")
	}

	// 校准传感器
	calibrated, err := svc.CalibrateSensor("s1")
	if err != nil {
		t.Fatalf("CalibrateSensor failed: %v", err)
	}
	if calibrated.Status != model.SensorStatusNormal {
		t.Errorf("expected normal, got %s", calibrated.Status)
	}
	if calibrated.LastCalibratedAt == nil {
		t.Errorf("expected last_calibrated_at set")
	}

	// 再次校准应失败
	_, err = svc.CalibrateSensor("s1")
	if err == nil || !errors.Is(err, store.ErrSensorAlreadyCalibrated) {
		t.Fatalf("expected ErrSensorAlreadyCalibrated, got %v", err)
	}

	// 旧的超限记录仍然存在，但查询待校准（阈值0.5）不应返回
	pending, err := svc.ListPendingSensorsByThreshold(0.5)
	if err != nil {
		t.Fatalf("ListPendingSensorsByThreshold failed: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("expected no pending sensors, got %d", len(pending))
	}

	// 检查旧现场测量记录仍保留
	fmFromStore, err := svc.store.GetFieldMeasurement(fm.ID)
	if err != nil {
		t.Fatalf("GetFieldMeasurement failed: %v", err)
	}
	if !fmFromStore.ExceedsThreshold {
		t.Errorf("old field measurement should still have ExceedsThreshold true")
	}
}

func TestListPendingSensorsByThreshold(t *testing.T) {
	svc, _, _ := setupService(t)
	refTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, _ = svc.AddReferenceMeasurement("s1", 20.0, refTime)
	// 漂移0.6，超限
	_, _ = svc.AddFieldMeasurement("s1", 20.6, refTime.Add(time.Hour))
	// 阈值0.7应该查不到，0.5应该查到
	pending, _ := svc.ListPendingSensorsByThreshold(0.7)
	if len(pending) != 0 {
		t.Errorf("expected no pending with threshold 0.7, got %d", len(pending))
	}
	pending, _ = svc.ListPendingSensorsByThreshold(0.5)
	if len(pending) != 1 {
		t.Errorf("expected 1 pending with threshold 0.5, got %d", len(pending))
	}
	// 检查漂移值
	if pending[0].ID != "s1" {
		t.Errorf("expected sensor s1, got %s", pending[0].ID)
	}
}

func TestAddFieldMeasurement_NoReference(t *testing.T) {
	svc, _, _ := setupService(t)
	_, err := svc.AddFieldMeasurement("s1", 21.0, time.Now())
	if err == nil || err.Error() != "传感器无参考测量，请先录入参考测量" {
		t.Fatalf("expected no reference error, got %v", err)
	}
}

func TestFixedClockProducesUniqueMeasurementIDs(t *testing.T) {
	svc, _, _ := setupService(t)
	measuredAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	ref1, err := svc.AddReferenceMeasurement("s1", 20, measuredAt)
	if err != nil {
		t.Fatal(err)
	}
	ref2, err := svc.AddReferenceMeasurement("s1", 21, measuredAt.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if ref1.ID == ref2.ID {
		t.Fatalf("固定时钟下参考测量 ID 重复: %s", ref1.ID)
	}
	fm1, err := svc.AddFieldMeasurement("s1", 21.1, measuredAt.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	fm2, err := svc.AddFieldMeasurement("s1", 21.2, measuredAt.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if fm1.ID == fm2.ID {
		t.Fatalf("固定时钟下现场测量 ID 重复: %s", fm1.ID)
	}
}

// stepClock 可推进时钟，用于让第二次复核若成功会写入更新的时间，从而断言时间未被覆盖
type stepClock struct {
	t time.Time
}

func (c *stepClock) Now() time.Time { return c.t }
func (c *stepClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func TestConcurrentReviewOnlySucceedsOnce(t *testing.T) {
	svc, _, _ := setupService(t)
	measuredAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_, _ = svc.AddReferenceMeasurement("s1", 20, measuredAt)
	fm, _ := svc.AddFieldMeasurement("s1", 21, measuredAt.Add(time.Hour))

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, reviewer := range []string{"甲", "乙"} {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			_, err := svc.ReviewFieldMeasurement(fm.ID, name)
			results <- err
		}(reviewer)
	}
	wg.Wait()
	close(results)

	successes := 0
	conflicts := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, store.ErrFieldAlreadyReviewed):
			conflicts++
		default:
			t.Fatalf("意外错误: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("期望一次成功一次冲突，实际 success=%d conflict=%d", successes, conflicts)
	}
}

// 辅助测试，确保 math 使用
var _ = math.Abs
