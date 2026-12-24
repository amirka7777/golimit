package golimit

import (
	"testing"
	"time"
)

type mapLimiter map[string]bool
type sliceLimiter []bool
type funcLimiter func() bool
type chanLimiter chan bool

func (mapLimiter) Allow() bool    { return true }
func (sliceLimiter) Allow() bool  { return true }
func (f funcLimiter) Allow() bool { return f() }
func (chanLimiter) Allow() bool   { return true }

func TestIsNilLimiter(t *testing.T) {
	fw, err := NewFixedWindow(1, time.Second)
	if err != nil {
		t.Fatalf("Не удалось создать FixedWindow: %v", err)
	}
	for _, tc := range []struct {
		name    string
		limiter Limiter
		want    bool
	}{
		{"nil", nil, true},
		{"typed_nil", (*FixedWindow)(nil), true},
		{"pointer", fw, false},
		{"struct", alwaysAllowLimiter{}, false},
		{"nil_map", mapLimiter(nil), true},
		{"map", mapLimiter{}, false},
		{"nil_slice", sliceLimiter(nil), true},
		{"slice", sliceLimiter{}, false},
		{"nil_func", funcLimiter(nil), true},
		{"func", funcLimiter(func() bool { return true }), false},
		{"nil_chan", chanLimiter(nil), true},
		{"chan", make(chanLimiter), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isNilLimiter(tc.limiter); got != tc.want {
				t.Errorf("Для %T получено %t, ожидалось %t", tc.limiter, got, tc.want)
			}
		})
	}
}
