package scheduler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/infrastructure/logger"

	_ "github.com/lib/pq" // PostgreSQL driver
	"go.uber.org/zap"
)

// HTTPJobExecutor - Concrete implementation của JobExecutor interface
// Xử lý execution cho 3 loại job: HTTP, Database, Script
// Sử dụng HTTP client với timeout để execute HTTP jobs
type HTTPJobExecutor struct {
	logger     *logger.Logger // Logger để ghi log execution details
	httpClient *http.Client   // HTTP client với timeout configuration
}

// NewHTTPJobExecutor - Constructor để tạo HTTPJobExecutor mới
// Cấu hình HTTP client với timeout 30 seconds
func NewHTTPJobExecutor(logger *logger.Logger) *HTTPJobExecutor {
	return &HTTPJobExecutor{
		logger: logger,
		httpClient: &http.Client{
			Timeout: 30 * time.Second, // Timeout cho HTTP requests
		},
	}
}

// ExecuteJob - Main method để execute job dựa trên JobType
// Switch giữa các loại job: HTTP, Database, Script
// Return JobData với execution results
func (e *HTTPJobExecutor) ExecuteJob(ctx context.Context, job *entities.BackgroundJob) (*entities.JobData, error) {
	switch job.JobType {
	case entities.JobTypeHTTP:
		return e.executeHTTPJob(ctx, job)
	case entities.JobTypeDatabase:
		return e.executeDatabaseJob(ctx, job)
	case entities.JobTypeScript:
		return e.executeScriptJob(ctx, job)
	default:
		return nil, fmt.Errorf("unsupported job type: %s", job.JobType)
	}
}

// executeHTTPJob - Execute HTTP request job
// Luồng xử lý:
// 1. Log job execution start với detailed metadata
// 2. Prepare HTTP request (method, headers, body)
// 3. Execute HTTP request với context timeout
// 4. Capture response và status code
// 5. Log execution completion với results
func (e *HTTPJobExecutor) executeHTTPJob(ctx context.Context, job *entities.BackgroundJob) (*entities.JobData, error) {
	// Ghi log bắt đầu execution với format chuẩn
	startTime := time.Now()

	// Log theo yêu cầu: "Job {tên job} đang được thực thi"
	e.logger.Info(fmt.Sprintf("Job %s đang được thực thi", job.Name),
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.String("job_type", string(job.JobType)),
		zap.String("endpoint", job.Endpoint),
		zap.Time("started_at", startTime),
		zap.String("executed_by", "background-job-service"),
		zap.String("event_type", "job_execution_start"),
	)

	// Default to GET nếu method không được specify
	method := "GET"
	if job.Method != "" {
		method = strings.ToUpper(job.Method)
	}

	// Prepare request body
	var body io.Reader
	if job.InputData != nil && len(job.InputData) > 0 {
		if method == "POST" || method == "PUT" || method == "PATCH" {
			jsonBody, err := json.Marshal(job.InputData)
			if err != nil {
				e.logger.Error("Failed to marshal input data",
					zap.String("job_id", job.ID.String()),
					zap.Error(err),
				)
				return nil, fmt.Errorf("failed to marshal input data: %w", err)
			}
			body = bytes.NewBuffer(jsonBody)
		}
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, method, job.Endpoint, body)
	if err != nil {
		e.logger.Error("Failed to create HTTP request",
			zap.String("job_id", job.ID.String()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set default content type for requests with body
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// Add custom headers
	if job.Headers != nil {
		for key, value := range job.Headers {
			if strValue, ok := value.(string); ok {
				req.Header.Set(key, strValue)
			}
		}
	}

	// Log the request details
	e.logger.Info("Executing HTTP job",
		zap.String("job_id", job.ID.String()),
		zap.String("method", method),
		zap.String("url", job.Endpoint),
		zap.String("event_type", "http_request"),
	)

	// Execute request
	resp, err := e.httpClient.Do(req)
	if err != nil {
		duration := time.Since(startTime).Milliseconds()
		e.logger.Error("HTTP job execution failed",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
			zap.Error(err),
			zap.Int64("duration_ms", duration),
			zap.String("event_type", "job_execution_error"),
		)
		return nil, fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer resp.Body.Close()

	// Read response
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		duration := time.Since(startTime).Milliseconds()
		e.logger.Error("Failed to read response body",
			zap.String("job_id", job.ID.String()),
			zap.Error(err),
			zap.Int64("duration_ms", duration),
		)
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	duration := time.Since(startTime).Milliseconds()

	// Log completion với format chuẩn
	e.logger.Info("Job execution completed",
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.String("job_type", string(job.JobType)),
		zap.Int("status_code", resp.StatusCode),
		zap.Int64("duration_ms", duration),
		zap.Time("completed_at", time.Now()),
		zap.String("executed_by", "background-job-service"),
		zap.String("event_type", "job_execution_complete"),
	)

	// Prepare result
	result := entities.JobData{
		"status_code":     resp.StatusCode,
		"response_body":   string(responseBody),
		"duration_ms":     duration,
		"timestamp":       time.Now().Format(time.RFC3339),
		"method":          method,
		"endpoint":        job.Endpoint,
		"execution_time":  startTime.Format(time.RFC3339),
		"completion_time": time.Now().Format(time.RFC3339),
	}

	// Add response headers to result
	headers := make(map[string]string)
	for key, values := range resp.Header {
		if len(values) > 0 {
			headers[key] = values[0]
		}
	}
	result["response_headers"] = headers

	// Try to parse JSON response if possible
	var jsonResponse interface{}
	if err := json.Unmarshal(responseBody, &jsonResponse); err == nil {
		result["parsed_response"] = jsonResponse
	}

	// Check if request was successful
	if resp.StatusCode >= 400 {
		errorMsg := fmt.Sprintf("HTTP request failed with status %d", resp.StatusCode)
		e.logger.Error("HTTP job failed",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
			zap.Int("status_code", resp.StatusCode),
			zap.String("response", string(responseBody)),
			zap.String("event_type", "job_execution_failed"),
		)
		result["error"] = errorMsg
		result["success"] = false
		return &result, fmt.Errorf(errorMsg)
	}

	result["success"] = true
	return &result, nil
}

func (e *HTTPJobExecutor) executeDatabaseJob(ctx context.Context, job *entities.BackgroundJob) (*entities.JobData, error) {
	startTime := time.Now()

	// Log job execution start
	e.logger.Info(fmt.Sprintf("Job %s đang được thực thi", job.Name),
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.String("job_type", string(job.JobType)),
		zap.Time("started_at", startTime),
		zap.String("executed_by", "background-job-service"),
		zap.String("event_type", "job_execution_start"),
	)

	// Extract database connection info and query from input data
	var databaseURL string
	var query string
	var queryParams []interface{}

	if job.InputData != nil {
		if dbURL, exists := job.InputData["database_url"]; exists {
			if urlStr, ok := dbURL.(string); ok {
				databaseURL = urlStr
			}
		}
		if sqlQuery, exists := job.InputData["query"]; exists {
			if queryStr, ok := sqlQuery.(string); ok {
				query = queryStr
			}
		}
		if params, exists := job.InputData["parameters"]; exists {
			if paramsSlice, ok := params.([]interface{}); ok {
				queryParams = paramsSlice
			}
		}
	}

	// Validate required parameters
	if databaseURL == "" {
		errorMsg := "database_url is required for database jobs"
		e.logger.Error("Database job failed: missing database_url",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
		)
		return nil, fmt.Errorf(errorMsg)
	}

	if query == "" {
		errorMsg := "query is required for database jobs"
		e.logger.Error("Database job failed: missing query",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
		)
		return nil, fmt.Errorf(errorMsg)
	}

	// Execute database query
	result, err := e.executeDatabaseQuery(ctx, databaseURL, query, queryParams)
	if err != nil {
		duration := time.Since(startTime).Milliseconds()
		e.logger.Error("Database job execution failed",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
			zap.Error(err),
			zap.Int64("duration_ms", duration),
			zap.String("event_type", "job_execution_error"),
		)
		return nil, err
	}

	duration := time.Since(startTime).Milliseconds()

	// Log completion
	e.logger.Info("Database job completed successfully",
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.Int64("duration_ms", duration),
		zap.String("event_type", "job_execution_complete"),
	)

	result["duration_ms"] = duration
	result["timestamp"] = time.Now().Format(time.RFC3339)
	result["execution_time"] = startTime.Format(time.RFC3339)
	result["completion_time"] = time.Now().Format(time.RFC3339)
	result["success"] = true

	return &result, nil
}

func (e *HTTPJobExecutor) executeScriptJob(ctx context.Context, job *entities.BackgroundJob) (*entities.JobData, error) {
	startTime := time.Now()

	// Log job execution start
	e.logger.Info(fmt.Sprintf("Job %s đang được thực thi", job.Name),
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.String("job_type", string(job.JobType)),
		zap.Time("started_at", startTime),
		zap.String("executed_by", "background-job-service"),
		zap.String("event_type", "job_execution_start"),
	)

	// Extract script info from input data
	var scriptPath string
	var scriptArgs []string
	var workingDir string
	var interpreter string = "bash" // default

	if job.InputData != nil {
		if path, exists := job.InputData["script_path"]; exists {
			if pathStr, ok := path.(string); ok {
				scriptPath = pathStr
			}
		}
		if args, exists := job.InputData["args"]; exists {
			if argsSlice, ok := args.([]interface{}); ok {
				for _, arg := range argsSlice {
					if argStr, ok := arg.(string); ok {
						scriptArgs = append(scriptArgs, argStr)
					}
				}
			}
		}
		if wd, exists := job.InputData["working_directory"]; exists {
			if wdStr, ok := wd.(string); ok {
				workingDir = wdStr
			}
		}
		if interp, exists := job.InputData["interpreter"]; exists {
			if interpStr, ok := interp.(string); ok {
				interpreter = interpStr
			}
		}
	}

	// Validate required parameters
	if scriptPath == "" {
		errorMsg := "script_path is required for script jobs"
		e.logger.Error("Script job failed: missing script_path",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
		)
		return nil, fmt.Errorf(errorMsg)
	}

	// Execute script
	result, err := e.executeScript(ctx, interpreter, scriptPath, scriptArgs, workingDir)
	if err != nil {
		duration := time.Since(startTime).Milliseconds()
		e.logger.Error("Script job execution failed",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
			zap.Error(err),
			zap.Int64("duration_ms", duration),
			zap.String("event_type", "job_execution_error"),
		)
		return nil, err
	}

	duration := time.Since(startTime).Milliseconds()

	// Log completion
	e.logger.Info("Script job completed successfully",
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.Int64("duration_ms", duration),
		zap.String("event_type", "job_execution_complete"),
	)

	result["duration_ms"] = duration
	result["timestamp"] = time.Now().Format(time.RFC3339)
	result["execution_time"] = startTime.Format(time.RFC3339)
	result["completion_time"] = time.Now().Format(time.RFC3339)
	result["success"] = true

	return &result, nil
}

// executeDatabaseQuery executes a database query with parameters
func (e *HTTPJobExecutor) executeDatabaseQuery(ctx context.Context, databaseURL, query string, params []interface{}) (entities.JobData, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}
	defer db.Close()

	// Test connection
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	result := entities.JobData{
		"query":      query,
		"parameters": params,
	}

	// Determine query type
	queryType := "SELECT"
	if len(query) > 6 {
		switch strings.ToUpper(query[:6]) {
		case "SELECT":
			queryType = "SELECT"
		case "INSERT", "UPDATE", "DELETE":
			queryType = "MODIFY"
		case "CREATE", "ALTER ", "DROP T":
			queryType = "DDL"
		}
	}

	if queryType == "SELECT" {
		rows, err := db.QueryContext(ctx, query, params...)
		if err != nil {
			return nil, fmt.Errorf("failed to execute query: %w", err)
		}
		defer rows.Close()

		// Get column names
		columns, err := rows.Columns()
		if err != nil {
			return nil, fmt.Errorf("failed to get columns: %w", err)
		}

		var resultRows []map[string]interface{}
		for rows.Next() {
			// Create a slice of interface{} to represent each column
			values := make([]interface{}, len(columns))
			valuePtrs := make([]interface{}, len(columns))
			for i := range values {
				valuePtrs[i] = &values[i]
			}

			if err := rows.Scan(valuePtrs...); err != nil {
				return nil, fmt.Errorf("failed to scan row: %w", err)
			}

			// Create map for this row
			rowMap := make(map[string]interface{})
			for i, col := range columns {
				val := values[i]
				// Convert []byte to string for readability
				if b, ok := val.([]byte); ok {
					rowMap[col] = string(b)
				} else {
					rowMap[col] = val
				}
			}
			resultRows = append(resultRows, rowMap)
		}

		result["rows"] = resultRows
		result["row_count"] = len(resultRows)
		result["columns"] = columns
		result["query_type"] = "SELECT"

	} else {
		// For INSERT, UPDATE, DELETE, DDL
		execResult, err := db.ExecContext(ctx, query, params...)
		if err != nil {
			return nil, fmt.Errorf("failed to execute query: %w", err)
		}

		rowsAffected, err := execResult.RowsAffected()
		if err != nil {
			e.logger.Warn("Could not get rows affected", zap.Error(err))
			rowsAffected = 0
		}

		result["rows_affected"] = rowsAffected
		result["query_type"] = queryType

		if queryType == "INSERT" {
			if lastInsertID, err := execResult.LastInsertId(); err == nil {
				result["last_insert_id"] = lastInsertID
			}
		}
	}

	return result, nil
}

// executeScript executes a script with given interpreter and arguments
func (e *HTTPJobExecutor) executeScript(ctx context.Context, interpreter, scriptPath string, args []string, workingDir string) (entities.JobData, error) {
	// Build command
	var cmd *exec.Cmd

	// Prepare command arguments
	cmdArgs := append([]string{scriptPath}, args...)
	cmd = exec.CommandContext(ctx, interpreter, cmdArgs...)

	// Set working directory if specified
	if workingDir != "" {
		cmd.Dir = workingDir
	}

	// Capture output
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Execute command
	startTime := time.Now()
	err := cmd.Run()
	duration := time.Since(startTime)

	result := entities.JobData{
		"script_path":           scriptPath,
		"interpreter":           interpreter,
		"args":                  args,
		"working_directory":     workingDir,
		"stdout":                stdout.String(),
		"stderr":                stderr.String(),
		"execution_duration_ms": duration.Milliseconds(),
	}

	if err != nil {
		result["exit_code"] = -1
		result["error"] = err.Error()
		result["success"] = false

		// Check if it's an exit error to get the actual exit code
		if exitError, ok := err.(*exec.ExitError); ok {
			result["exit_code"] = exitError.ExitCode()
		}

		return result, fmt.Errorf("script execution failed: %w", err)
	}

	result["exit_code"] = 0
	result["success"] = true

	return result, nil
}

// LogExecutionResult logs the detailed execution result to file
func (e *HTTPJobExecutor) LogExecutionResult(job *entities.BackgroundJob, execution *entities.JobExecution, result *entities.JobData, err error) {
	// Log detailed execution information to file
	logData := map[string]interface{}{
		"execution_id": execution.ID.String(),
		"job_id":       job.ID.String(),
		"job_name":     job.Name,
		"job_type":     string(job.JobType),
		"status":       string(execution.Status),
		"started_at":   execution.StartedAt,
		"completed_at": execution.CompletedAt,
		"duration_ms":  execution.Duration,
		"retry_count":  execution.RetryCount,
		"executed_by":  execution.ExecutedBy,
	}

	if result != nil {
		logData["result"] = *result
	}

	if err != nil {
		logData["error"] = err.Error()
		e.logger.Error("Job execution result logged",
			zap.String("job_id", job.ID.String()),
			zap.String("execution_id", execution.ID.String()),
			zap.Any("execution_details", logData),
			zap.String("event_type", "execution_result"),
		)
	} else {
		e.logger.Info("Job execution result logged",
			zap.String("job_id", job.ID.String()),
			zap.String("execution_id", execution.ID.String()),
			zap.Any("execution_details", logData),
			zap.String("event_type", "execution_result"),
		)
	}
}
