package performance

import (
	"fmt"
	"time"
)

// CodeTimer measures the time between reports.
type CodeTimer struct {
	start time.Time
}

// NewCodeTimer returns a CodeTimer that starts now.
func NewCodeTimer() CodeTimer {
	return CodeTimer{start: time.Now()}
}

// Duration prints step and the time since the last report, and starts timing again.
func (t *CodeTimer) Duration(step string) {
	elapsed := time.Since(t.start)
	fmt.Printf("%s Elapsed: %v\n", step, elapsed)
	t.start = time.Now()
}

// DurationMS is Duration, with the time in milliseconds.
func (t *CodeTimer) DurationMS(step string) {
	elapsed := time.Since(t.start)
	fmt.Printf("%s Elapsed: %.3fms\n", step, float64(elapsed)/float64(time.Millisecond))
	t.start = time.Now()
}
