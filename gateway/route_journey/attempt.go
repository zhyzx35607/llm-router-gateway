package route_journey

type Attempt struct {
	Model         string `json:"model"`
	Provider      string `json:"provider"`
	UpstreamModel string `json:"upstream_model"`
	LatencyMS     int64  `json:"latency_ms"`
	StatusCode    int    `json:"status_code"`
	Outcome       string `json:"outcome"`
	Reason        string `json:"reason,omitempty"`
}
