package ima

import (
	"testing"
	"time"
)

func TestLimiterAIMD(t *testing.T) {
	l := NewLimiter(250)
	if l.cur != 250*time.Millisecond {
		t.Fatalf("初始间隔错误: %v", l.cur)
	}
	for i := 0; i < 5; i++ {
		l.OnSuccess()
	}
	if l.cur >= 250*time.Millisecond {
		t.Fatalf("成功后未提速: %v", l.cur)
	}
	t.Logf("5连成功 -> interval=%v", l.cur)
}

func TestLimiterBackoff(t *testing.T) {
	l := NewLimiter(250)
	l.OnFailure(true)
	if l.cur != 500*time.Millisecond {
		t.Fatalf("限流未乘2降速: %v", l.cur)
	}
	if l.cooldownUntil.Before(time.Now().Add(500 * time.Millisecond)) {
		t.Fatal("限流未设退避")
	}
	l.OnFailure(true)
	if l.cur != 1000*time.Millisecond {
		t.Fatalf("二次限流未再降速: %v", l.cur)
	}
	t.Logf("2次限流 -> interval=%v cooldown=%v", l.cur, l.cooldownUntil.Sub(time.Now()).Round(time.Second))
	l.OnSuccess()
	if l.failStreak != 0 {
		t.Fatal("成功后未清失败计数")
	}
}

func TestLimiterBounds(t *testing.T) {
	l := NewLimiter(250)
	l.SetBounds(100, 5000, 0.3)
	for i := 0; i < 10; i++ {
		l.OnFailure(true)
	}
	if l.cur > 5000*time.Millisecond {
		t.Fatalf("超过上限: %v", l.cur)
	}
	t.Logf("10次限流封顶 interval=%v", l.cur)
}
