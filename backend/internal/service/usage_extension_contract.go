package service

// UserConsolePeriodUsageStats is a narrow usage aggregation DTO shared with
// extensions. It contains no TokenHub ownership or authorization state.
type UserConsolePeriodUsageStats struct {
	SuccessfulRequests  int64   `json:"successful_requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	ActualCost          float64 `json:"actual_cost"`
	AverageDurationMs   float64 `json:"average_duration_ms"`
	P95DurationMs       float64 `json:"p95_duration_ms"`
}

// UserConsoleAPIKeyRankingItem is the extension-neutral key ranking result.
type UserConsoleAPIKeyRankingItem struct {
	APIKeyID         int64   `json:"api_key_id"`
	APIKeyName       string  `json:"api_key_name"`
	Requests         int64   `json:"requests"`
	FailedRequests   int64   `json:"failed_requests"`
	TotalTokens      int64   `json:"total_tokens"`
	ActualCost       float64 `json:"actual_cost"`
	QualityAvailable bool    `json:"quality_available"`
}
