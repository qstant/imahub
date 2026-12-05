package ima

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// Limiter 自适应限速器。
// 设计目标：稳定匀速输出，不与同一 API 的其他调用方硬碰；一旦被限流就主动降速退避，
// 而不是疯狂重试把 API 打爆导致更长的封禁。
// 策略：基础间隔 + 随机抖动 + AIMD（加性增 / 乘性减） + 失败指数退避。
type Limiter struct {
	mu            sync.Mutex
	base          time.Duration // 配置的基础间隔
	cur           time.Duration // 当前实际间隔（自适应）
	min           time.Duration // 间隔下限
	max           time.Duration // 间隔上限
	jitter        float64       // 抖动比例 0~0.5
	okStreak      int           // 连续成功次数
	failStreak    int           // 连续失败次数
	cooldownUntil time.Time     // 退避到此刻
	lastTime      time.Time     // 上次实际发请求时刻
	limited       int           // 累计命中限流次数
	errors        int           // 累计普通失败次数
}

// NewLimiter 用 throttle_ms 创建限速器。
func NewLimiter(throttleMS int) *Limiter {
	base := time.Duration(throttleMS) * time.Millisecond
	if base <= 0 {
		base = 250 * time.Millisecond
	}
	min := base / 2
	if min < 50*time.Millisecond {
		min = 50 * time.Millisecond
	}
	return &Limiter{
		base: base, cur: base, min: min,
		max: 60 * time.Second, jitter: 0.20,
	}
}

// SetBounds 允许用配置覆盖间隔上下限与抖动（daemon 用）。
func (l *Limiter) SetBounds(minMS, maxMS int, jitter float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if minMS > 0 {
		m := time.Duration(minMS) * time.Millisecond
		l.min = m
		if l.cur < m {
			l.cur = m
		}
	}
	if maxMS > 0 {
		l.max = time.Duration(maxMS) * time.Millisecond
	}
	if jitter >= 0 && jitter <= 0.5 {
		l.jitter = jitter
	}
}

// Wait 在每次请求前调用。保证相邻请求间隔至少为当前间隔（含抖动），
// 处于退避期时阻塞到退避结束。
func (l *Limiter) Wait() {
	l.mu.Lock()
	now := time.Now()
	wait := l.cur
	if l.jitter > 0 {
		f := 1 + (rand.Float64()*2-1)*l.jitter
		wait = time.Duration(float64(wait) * f)
	}
	if wait < l.min {
		wait = l.min
	}
	if now.Before(l.cooldownUntil) {
		cd := l.cooldownUntil.Sub(now)
		if cd > wait {
			wait = cd
		}
		l.cooldownUntil = time.Time{}
	}
	if !l.lastTime.IsZero() {
		if since := now.Sub(l.lastTime); since < wait {
			wait -= since
		} else {
			wait = 0
		}
	}
	l.mu.Unlock()

	if wait > 0 {
		time.Sleep(wait)
	}

	l.mu.Lock()
	l.lastTime = time.Now()
	l.mu.Unlock()
}

// OnSuccess 上传成功：连续成功逐步加性提速，向基础间隔收敛。
func (l *Limiter) OnSuccess() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failStreak = 0
	l.okStreak++
	if l.okStreak >= 5 && l.cur > l.min {
		l.cur = l.cur * 9 / 10
		if l.cur < l.min {
			l.cur = l.min
		}
		l.okStreak = 0
	}
}

// OnFailure 上传失败。rateLimited=true 表示命中限流（429/403/5xx）：
// 立即乘性降速 + 指数退避；普通失败则温和降速。
func (l *Limiter) OnFailure(rateLimited bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.okStreak = 0
	l.failStreak++
	if rateLimited {
		l.limited++
		l.cur = l.cur * 2
		if l.cur > l.max {
			l.cur = l.max
		}
		shift := l.failStreak
		if shift > 6 {
			shift = 6
		}
		backoff := time.Duration(1<<uint(shift)) * time.Second
		if backoff > 2*time.Minute {
			backoff = 2 * time.Minute
		}
		l.cooldownUntil = time.Now().Add(backoff)
	} else {
		l.errors++
		l.cur = l.cur * 3 / 2
		if l.cur > l.max {
			l.cur = l.max
		}
	}
}

// Status 返回当前调速状态文本（供心跳与日志）。
func (l *Limiter) Status() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	cd := ""
	now := time.Now()
	if now.Before(l.cooldownUntil) {
		cd = fmt.Sprintf(" cooldown=%s", l.cooldownUntil.Sub(now).Round(time.Second))
	}
	return fmt.Sprintf("interval=%s base=%s ok=%d fail=%d limited=%d errors=%d%s",
		l.cur.Round(time.Millisecond), l.base.Round(time.Millisecond),
		l.okStreak, l.failStreak, l.limited, l.errors, cd)
}
