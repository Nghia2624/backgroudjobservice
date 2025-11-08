package logger

import (
	"fmt"
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Logger - Wrapper struct cho Zap logger với enhanced functionality
// Cung cấp structured logging, file output, và specialized logging methods
type Logger struct {
	*zap.Logger // Embed Zap logger để inherit tất cả methods
}

// NewLogger - Constructor để tạo configured logger instance
// Input: level - log level (debug/info/warn/error), logFile - output file path
// Return: Logger instance với dual output (console + file) và JSON formatting
func NewLogger(level, logFile string) (*Logger, error) {
	// Tạo log directory nếu chưa tồn tại
	logDir := filepath.Dir(logFile)
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, err
	}

	// Parse và validate log level từ string
	var zapLevel zapcore.Level
	switch level {
	case "debug":
		zapLevel = zapcore.DebugLevel
	case "info":
		zapLevel = zapcore.InfoLevel
	case "warn":
		zapLevel = zapcore.WarnLevel
	case "error":
		zapLevel = zapcore.ErrorLevel
	default:
		zapLevel = zapcore.InfoLevel // Default fallback level
	}
	// Cấu hình encoder với format chuẩn và UTF-8 support cho Vietnamese characters
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "timestamp",  // Key cho timestamp field
		LevelKey:       "level",      // Key cho log level field
		NameKey:        "logger",     // Key cho logger name field
		CallerKey:      "caller",     // Key cho caller information
		MessageKey:     "message",    // Key cho log message
		StacktraceKey:  "stacktrace", // Key cho stack trace
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.CapitalLevelEncoder, // Uppercase level names
		EncodeTime:     zapcore.RFC3339TimeEncoder,  // ISO format: 2006-01-02T15:04:05Z07:00
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder, // File:line format
	}

	// File output configuration - JSON format cho machine readability với UTF-8 support
	fileEncoderConfig := encoderConfig
	fileEncoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder // lowercase for consistency
	fileEncoderConfig.EncodeCaller = zapcore.FullCallerEncoder    // detailed caller info
	fileCore := zapcore.NewCore(
		zapcore.NewJSONEncoder(fileEncoderConfig),
		zapcore.AddSync(getUTF8LogWriter(logFile)),
		zapLevel,
	)

	// Console output - more readable format với UTF-8 support
	consoleEncoderConfig := encoderConfig
	consoleEncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	consoleEncoderConfig.EncodeCaller = zapcore.ShortCallerEncoder
	consoleCore := zapcore.NewCore(
		zapcore.NewConsoleEncoder(consoleEncoderConfig),
		zapcore.AddSync(getUTF8ConsoleWriter()),
		zapLevel,
	)

	// Combine cores
	core := zapcore.NewTee(fileCore, consoleCore)

	// Create logger
	logger := zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))

	return &Logger{logger}, nil
}

func getLogWriter(logFile string) zapcore.WriteSyncer {
	file, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		// Fallback to stdout if file creation fails
		return zapcore.AddSync(os.Stdout)
	}
	return zapcore.AddSync(file)
}

// getUTF8LogWriter creates a UTF-8 compatible log file writer
func getUTF8LogWriter(logFile string) zapcore.WriteSyncer {
	file, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		// Fallback to stdout if file creation fails
		return zapcore.AddSync(os.Stdout)
	}
	return zapcore.AddSync(file)
}

// getUTF8ConsoleWriter creates a UTF-8 compatible console writer
func getUTF8ConsoleWriter() zapcore.WriteSyncer {
	return zapcore.AddSync(os.Stdout)
}

// Job-specific logging methods với định dạng chuẩn
func (l *Logger) LogJobStart(jobID, jobName string) {
	l.Info(fmt.Sprintf("Job %s đang được thực thi", jobName),
		zap.String("job_id", jobID),
		zap.String("job_name", jobName),
		zap.String("status", "STARTED"),
		zap.String("event_type", "job_execution_start"),
		zap.String("executor", "background-job-service"),
	)
}

func (l *Logger) LogJobComplete(jobID, jobName string, duration int64) {
	l.Info(fmt.Sprintf("Job %s đã hoàn thành thành công", jobName),
		zap.String("job_id", jobID),
		zap.String("job_name", jobName),
		zap.String("status", "COMPLETED"),
		zap.Int64("duration_ms", duration),
		zap.String("event_type", "job_execution_complete"),
		zap.String("executor", "background-job-service"),
	)
}

func (l *Logger) LogJobError(jobID, jobName, errorMessage string) {
	l.Error(fmt.Sprintf("Job %s thực thi thất bại", jobName),
		zap.String("job_id", jobID),
		zap.String("job_name", jobName),
		zap.String("status", "FAILED"),
		zap.String("error", errorMessage),
		zap.String("event_type", "job_execution_error"),
		zap.String("executor", "background-job-service"),
	)
}

func (l *Logger) LogJobScheduled(jobID, jobName, schedule string, nextExecution string) {
	l.Info(fmt.Sprintf("Job %s đã được lập lịch", jobName),
		zap.String("job_id", jobID),
		zap.String("job_name", jobName),
		zap.String("schedule", schedule),
		zap.String("next_execution", nextExecution),
		zap.String("event_type", "job_scheduled"),
	)
}

func (l *Logger) LogJobCancelled(jobID, jobName, reason string) {
	l.Warn(fmt.Sprintf("Job %s đã bị hủy", jobName),
		zap.String("job_id", jobID),
		zap.String("job_name", jobName),
		zap.String("reason", reason),
		zap.String("event_type", "job_cancelled"),
	)
}

func (l *Logger) LogAPIRequest(method, path, userID string, statusCode int, duration int64) {
	l.Info(fmt.Sprintf("API Request - %s %s bởi user %s", method, path, userID),
		zap.String("method", method),
		zap.String("path", path),
		zap.String("user_id", userID),
		zap.Int("status_code", statusCode),
		zap.Int64("duration_ms", duration),
		zap.String("event_type", "api_request"),
	)
}

func (l *Logger) LogAuthAttempt(username string, success bool, clientIP string) {
	if success {
		l.Info(fmt.Sprintf("Đăng nhập thành công cho user %s", username),
			zap.String("username", username),
			zap.Bool("success", success),
			zap.String("client_ip", clientIP),
			zap.String("event_type", "auth_success"),
		)
	} else {
		l.Warn(fmt.Sprintf("Đăng nhập thất bại cho user %s", username),
			zap.String("username", username),
			zap.Bool("success", success),
			zap.String("client_ip", clientIP),
			zap.String("event_type", "auth_failure"),
		)
	}
}

func (l *Logger) LogSystemEvent(event, message string, metadata map[string]interface{}) {
	fields := []zap.Field{
		zap.String("event", event),
		zap.String("message", message),
		zap.String("event_type", "system"),
	}

	for key, value := range metadata {
		fields = append(fields, zap.Any(key, value))
	}

	l.Info(fmt.Sprintf("Sự kiện hệ thống: %s", message), fields...)
}

func (l *Logger) LogJobModificationAttempt(jobID, jobName, currentStatus, userID string, allowed bool) {
	if allowed {
		l.Info(fmt.Sprintf("Sửa đổi job %s được phép - Status: %s", jobName, currentStatus),
			zap.String("job_id", jobID),
			zap.String("job_name", jobName),
			zap.String("current_status", currentStatus),
			zap.String("user_id", userID),
			zap.Bool("modification_allowed", allowed),
			zap.String("event_type", "job_modification_allowed"),
		)
	} else {
		l.Warn(fmt.Sprintf("Sửa đổi job %s bị từ chối - Job đang chạy (Status: %s)", jobName, currentStatus),
			zap.String("job_id", jobID),
			zap.String("job_name", jobName),
			zap.String("current_status", currentStatus),
			zap.String("user_id", userID),
			zap.Bool("modification_allowed", allowed),
			zap.String("event_type", "job_modification_denied"),
		)
	}
}

// LogJobExecution logs job execution với format chuẩn: timestamp - user - action - details
func (l *Logger) LogJobExecution(jobID, jobName, jobType, action, executor string, metadata map[string]interface{}) {
	fields := []zap.Field{
		zap.String("job_id", jobID),
		zap.String("job_name", jobName),
		zap.String("job_type", jobType),
		zap.String("action", action), // started, completed, failed
		zap.String("executed_by", executor),
		zap.String("event_type", "job_execution"),
	}

	for key, value := range metadata {
		fields = append(fields, zap.Any(key, value))
	}

	var actionVietnamese string
	switch action {
	case "started":
		actionVietnamese = "bắt đầu"
	case "completed":
		actionVietnamese = "hoàn thành"
	case "failed":
		actionVietnamese = "thất bại"
	default:
		actionVietnamese = action
	}

	message := fmt.Sprintf("Job %s %s bởi %s", jobName, actionVietnamese, executor)
	l.Info(message, fields...)
}

func (l *Logger) Sync() error {
	return l.Logger.Sync()
}
