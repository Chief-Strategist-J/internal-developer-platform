package kms

import (
	"runtime"
	"time"
)

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time {
	return time.Now()
}

func Zeroize(buf []byte) {
	clear(buf)
	runtime.KeepAlive(buf)
}
