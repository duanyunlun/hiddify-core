package hcore

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/hiddify/hiddify-core/v2/db"
	"github.com/sagernet/sing-box/log"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func logLevel(level LogLevel, msg string) {
	logger := log.StdLogger()
	switch level {
	case LogLevel_FATAL:
		logger.Error(msg)
	case LogLevel_TRACE:
		logger.Trace(msg)
	case LogLevel_DEBUG:
		logger.Debug(msg)
	case LogLevel_INFO:
		logger.Info(msg)
	case LogLevel_WARNING:
		logger.Warn(msg)
	case LogLevel_ERROR:
		logger.Error(msg)
	default:
		logger.Debug(msg)
	}
}

func init() {
	db.SetLogger(func(format string, args ...any) {
		Log(LogLevel_WARNING, LogType_CORE, "database: ", fmt.Sprintf(format, args...))
	})
}

func Log(level LogLevel, typ LogType, message ...any) {
	if level < LogLevel(static.logLevel.Load()) {
		return
	}
	msg := fmt.Sprintf("H %v %v", typ, fmt.Sprint(message...))
	logLevel(level, msg)
	publishLog(level, typ, fmt.Sprint(message...))
}

func publishLog(level LogLevel, typ LogType, message string) {
	if level < LogLevel(static.logLevel.Load()) {
		return
	}
	static.logObserver.Publish(&LogMessage{
		Level:   level,
		Type:    typ,
		Time:    timestamppb.New(time.Now()),
		Message: redactString(message),
	})
}

const logListenerBuffer = 1024

const (
	logSendEvery = 200 * time.Millisecond
	logSendCount = 256
)

func (s *CoreService) LogListener(req *LogRequest, stream grpc.ServerStreamingServer[LogMessage]) error {
	logSub := static.logObserver.Subscribe(logListenerBuffer)
	defer static.logObserver.Unsubscribe(logSub)
	return sendLogs(stream.Context(), logSub, req.GetLevel(), stream.Send)
}

func sendLogs(ctx context.Context, logs <-chan *LogMessage, level LogLevel, send func(*LogMessage) error) error {
	var pending []*LogMessage
	timer := time.NewTimer(logSendEvery)
	timer.Stop()
	defer timer.Stop()
	flush := func() error {
		for i, info := range pending {
			pending[i] = nil
			if err := send(info); err != nil {
				return err
			}
		}
		pending = pending[:0]
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case info, ok := <-logs:
			if !ok {
				return flush()
			}
			if info == nil || info.Level < level {
				continue
			}
			pending = append(pending, info)
			if info.Level >= LogLevel_WARNING || len(pending) >= logSendCount {
				timer.Stop()
				if err := flush(); err != nil {
					return err
				}
			} else if len(pending) == 1 {
				timer.Reset(logSendEvery)
			}
		case <-timer.C:
			if err := flush(); err != nil {
				return err
			}
		}
	}
}

func dumpGoroutinesToFile(path string) error {
	return os.WriteFile(path, []byte(goroutineDump()), 0o644)
}
