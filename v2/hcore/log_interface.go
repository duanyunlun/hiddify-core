package hcore

import (
	"os"
	"regexp"
	"strings"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
)

var (
	_ log.PlatformWriter     = (*LogInterface)(nil)
	_ daemon.PlatformHandler = (*LogInterface)(nil)
)

type LogInterface struct{}

func (h *LogInterface) WriteDebugMessage(message string) {
	h.WriteMessage(log.LevelDebug, message)
}

func (h *LogInterface) ConnectSSHAgent() (int32, error) {
	return 0, os.ErrInvalid
}

func (h *LogInterface) WriteMessage(level log.Level, message string) {
	coreLevel := convertLogLevel(level)
	if coreLevel < LogLevel(static.logLevel.Load()) {
		return
	}
	publishLog(coreLevel, LogType_SINGBOX, withoutLevelLabel(withoutColors(message)))
}

func convertLogLevel(level log.Level) LogLevel {
	switch level {
	case log.LevelTrace:
		return LogLevel_TRACE
	case log.LevelDebug:
		return LogLevel_DEBUG
	case log.LevelInfo:
		return LogLevel_INFO
	case log.LevelWarn:
		return LogLevel_WARNING
	case log.LevelError:
		return LogLevel_ERROR
	case log.LevelFatal, log.LevelPanic:
		return LogLevel_FATAL
	}
	return LogLevel_DEBUG
}

func withoutColors(message string) string {
	if strings.IndexByte(message, 0x1b) < 0 {
		return message
	}
	var b strings.Builder
	b.Grow(len(message))
	for i := 0; i < len(message); i++ {
		if message[i] == 0x1b && i+1 < len(message) && message[i+1] == '[' {
			j := i + 2
			for j < len(message) && (message[j] == ';' || (message[j] >= '0' && message[j] <= '9')) {
				j++
			}
			if j < len(message) && message[j] == 'm' {
				i = j
				continue
			}
		}
		b.WriteByte(message[i])
	}
	return b.String()
}

var singboxLevelLabel = regexp.MustCompile(`^(TRACE|DEBUG|INFO|WARN|ERROR|FATAL|PANIC)\[\d+\] `)

func withoutLevelLabel(message string) string {
	return singboxLevelLabel.ReplaceAllString(message, "")
}
