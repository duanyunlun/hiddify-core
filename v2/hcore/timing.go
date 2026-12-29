package hcore

import (
	"fmt"
	"log"
	"os"
	"time"
)

type stopwatch struct {
	operation   string
	begin, last time.Time
}

func newStopwatch(operation string) *stopwatch {
	now := time.Now()
	return &stopwatch{operation: operation, begin: now, last: now}
}

func (s *stopwatch) step(name string) {
	now := time.Now()
	s.report(fmt.Sprintf("%s: %s took %dms (total %dms)", s.operation, name, now.Sub(s.last).Milliseconds(), now.Sub(s.begin).Milliseconds()))
	s.last = now
}

func (s *stopwatch) done(outcome string) {
	s.report(fmt.Sprintf("%s: %s after %dms", s.operation, outcome, time.Since(s.begin).Milliseconds()))
}

func (s *stopwatch) report(message string) {
	reportTiming(message)
}

func reportTiming(message string) {
	lastStep.Store(&timedStep{message: message, at: time.Now()})
	logTiming(message)
}

func logTiming(message string) {
	message = redactString(message)
	log.Printf("[timing] %s", message)
	fmt.Fprintf(os.Stderr, "%s [timing] %s\n", time.Now().Format("15:04:05.000"), message)
	Log(LogLevel_INFO, LogType_CORE, "[timing] ", message)
}
