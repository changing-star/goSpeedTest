package lib

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"time"
	"example.com/stats"
)

type Latency struct {
	Min     string `json:"min"`
	Max     string `json:"max"`
	Average string `json:"average"`
	Median  string `json:"median"`
	Jitter  string `json:"jitter"`
}

type Speed struct {
	Size  string `json:"size"`
	Speed string `json:"speed"`
}

type Results struct {
	ServerLocation     string  `json:"server_location"`
	YourIP             string  `json:"your_ip"`
	Latency            Latency `json:"latency"`
	DownloadSpeeds     []Speed `json:"download_speeds"`
	UploadSpeeds       []Speed `json:"upload_speeds"`
	ListDownloadSpeeds []int   `json:"list_download_speeds,omitempty"`
}

type RequestResult struct {
	Started      time.Time
	DNSLookup    time.Duration
	TCPHandshake time.Duration
	SSLHandshake time.Duration
	TTFB         time.Duration
	Ended        time.Time
	ServerTiming float64
}

func Get(hostname string, path string) (string, error) {
	url := fmt.Sprintf("https://%s%s", hostname, path)

	resp, err := http.Get(url)
	if err != nil {
		return "", fmt.Errorf("error making GET request: %w", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code: %d %s", resp.StatusCode, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("error reading response body: %w", err)
	}
	return string(body), nil
}

func FetchServerLocationData() (map[string]string, error) {
	body, err := Get("speed.cloudflare.com", "/locations")
	if err != nil {
		return nil, err
	}

	type Location struct {
		Iata string `json:"iata"`
		City string `json:"string"`
	}
	var locations []Location

	if err := json.Unmarshal([]byte(body), &locations); err != nil {
		return nil, fmt.Errorf("error parsing JSON: %w", err)
	}

	result := make(map[string]string)
	for _, location := range locations {
		result[location.Iata] = location.City
	}

	return result, nil
}

func ParseCfCdnCgiTrace(text string) map[string]string {
	lines := strings.Split(text, "\n")
	result := make(map[string]string)

	for _, line := range lines {
		if line == "" {
			continue // Skip empty lines
		}

		parts := strings.SplitN(line, "=", 2) // Split into max 2 parts
		if len(parts) != 2 {
			continue // Skip malformed lines
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		if key != "" && value != "" {
			result[key] = value
		}
	}

	return result
}

func FetchCfCdnCgiTrace() (map[string]string, error) {
	hostname := "speed.cloudflare.com"
	path := "/cdn-cgi/trace"

	url := fmt.Sprintf("https://%s%s", hostname, path)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("error making GET request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d %s", resp.StatusCode, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading response body: %w", err)
	}

	return ParseCfCdnCgiTrace(string(body)), nil
}

func Request(options map[string]interface{}, data string) (*RequestResult, error) {
	var result RequestResult

	hostname := options["hostname"].(string)
	path := options["path"].(string)
	method := "GET"

	if m, ok := options["method"].(string); ok {
		method = m
	}

	var body io.Reader

	if data != "" {
		body = strings.NewReader(data)
	}
	url := fmt.Sprintf("https://%s%s", hostname, path)

	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %w", err)
	}

	if headers, ok := options["headers"].(map[string]string); ok {
		for key, value := range headers {
			req.Header.Set(key, value)
		}
	}
	result.Started = time.Now()

	trace := &httptrace.ClientTrace{
		DNSStart: func(dnsInfo httptrace.DNSStartInfo) {
			// DNS lookup started
		},
		DNSDone: func(dnsInfo httptrace.DNSDoneInfo) {
			result.DNSLookup = time.Since(result.Started)
		},
		ConnectStart: func(network, addr string) {
			// TCP connection started
		},
		ConnectDone: func(network, addr string, err error) {
			if err == nil {
				result.TCPHandshake = time.Since(result.Started) - result.DNSLookup
			}
		},
		TLSHandshakeStart: func() {
			// SSL handshake started
		},
		TLSHandshakeDone: func(state tls.ConnectionState, err error) {
			if err == nil {
				result.SSLHandshake = time.Since(result.Started) - result.DNSLookup - result.TCPHandshake
			}
		},
		GotFirstResponseByte: func() {
			result.TTFB = time.Since(result.Started)
		},
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: false,
		},
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}

	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	_, err = io.Copy(io.Discard, resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading response: %w", err)
	}

	result.Ended = time.Now()

	if serverTiming := resp.Header.Get("Server-Timing"); serverTiming != "" {
		if durStart := strings.Index(serverTiming, "dur="); durStart != -1 {
			durStr := serverTiming[durStart+4:]
			// Remove any trailing semicolons or spaces
			if end := strings.IndexAny(durStr, "; "); end != -1 {
				durStr = durStr[:end]
			}
			// Parse the duration
			if dur, err := strconv.ParseFloat(durStr, 64); err == nil {
				result.ServerTiming = dur
			}
		}
	}

	return &result, nil
}

func RequestAsync(options map[string]interface{}, data string) <-chan *asyncRequestResult {
	resultChan := make(chan *asyncRequestResult, 1)

	go func() {
		result, err := Request(options, data)
		resultChan <- &asyncRequestResult{
			result: result,
			err:    err,
		}
	}()

	return resultChan
}

type asyncRequestResult struct {
	result *RequestResult
	err    error
}

func CreateRequestOptions(hostname, path string) map[string]interface{} {
	return map[string]interface{}{
		"hostname": hostname,
		"path":     path,
		"method":   "GET",
	}
}

func PrintResult(result *RequestResult) {
	fmt.Printf("Timing Results:\n")
	fmt.Printf("  Started:       %v\n", result.Started.Format("15:04:05.000"))
	fmt.Printf("  DNS Lookup:    %v\n", result.DNSLookup)
	fmt.Printf("  TCP Handshake: %v\n", result.TCPHandshake)
	fmt.Printf("  SSL Handshake: %v\n", result.SSLHandshake)
	fmt.Printf("  TTFB:          %v\n", result.TTFB)
	fmt.Printf("  Ended:         %v\n", result.Ended.Format("15:04:05.000"))
	fmt.Printf("  Total:         %v\n", result.Ended.Sub(result.Started))
	if result.ServerTiming > 0 {
		fmt.Printf("  Server Timing: %.2fms\n", result.ServerTiming)
	}
}

func Download(bytes int) (*RequestResult, error){
	options := map[string]interface{}{
		"hostname": "speed.cloudflare.com",
		"path": fmt.Sprintf("/__down?bytes=%d", bytes),
		"method":   "GET",
	}
	return Request(options, "")
}

func Upload(bytes int) (*RequestResult, error) {
	// Create data string of specified length
	data := strings.Repeat("0", bytes)
	
	options := map[string]interface{}{
		"hostname": "speed.cloudflare.com",
		"path":     "/__up",
		"method":   "POST",
		"headers": map[string]string{
			"Content-Length": fmt.Sprintf("%d", len(data)),
			"Content-Type":   "application/octet-stream",
		},
	}

	return Request(options, data)
}


func MeasureSpeed(bytes int, durationMs float64) float64 {	
	if durationMs <= 0 {
		return 0
	}
	
	return (float64(bytes) * 8) / (durationMs / 1000) / 1e6
}

func MeasureSpeedFromResult(bytes int, result *RequestResult) float64 {
	// Calculate duration in milliseconds
	durationMs := result.Ended.Sub(result.Started).Seconds() * 1000
	return MeasureSpeed(bytes, durationMs)
}

func DownloadWithSpeed(bytes int) (float64, *RequestResult, error) {
	result, err := Download(bytes)
	if err != nil {
		return 0, nil, err
	}
	
	speed := MeasureSpeedFromResult(bytes, result)
	return speed, result, nil
}

func UploadWithSpeed(bytes int) (float64, *RequestResult, error){
	result, err := Upload(bytes)
	if err != nil {
		return 0, nil, err
	}
	speed := MeasureSpeedFromResult(bytes, result)
	return speed, result, nil
}

func DownloadAsync(bytes int) <-chan *DownloadResult {
	resultChan := make(chan *DownloadResult, 1)
	
	go func() {
		speed, result, err := DownloadWithSpeed(bytes)
		resultChan <- &DownloadResult{
			Speed:  speed,
			Result: result,
			Err:    err,
		}
	}()
	
	return resultChan
}


func UploadAsync(bytes int) <-chan *UploadResult {
	resultChan := make(chan *UploadResult, 1)
	
	go func() {
		speed, result, err := UploadWithSpeed(bytes)
		resultChan <- &UploadResult{
			Speed:  speed,
			Result: result,
			Err:    err,
		}
	}()
	
	return resultChan
}

type DownloadResult struct {
	Speed  float64
	Result *RequestResult
	Err    error
}

type UploadResult struct {
	Speed  float64
	Result *RequestResult
	Err    error
}

func MeasureLatency() (string, string, string, string, string, error){
	const numMeasurements = 20;
	
	results := make([]<-chan *DownloadResult, numMeasurements)

	for i := 0; i < numMeasurements; i++ {
		results[i] = DownloadAsync(1000)
	}
	var measurements []float64

	for i, resultChan := range results {
		select {
		case downloadResult := <-resultChan:
			if downloadResult.Err != nil {
				fmt.Printf("Error in latency measurement %d: %v\n", i+1, downloadResult.Err)
				continue
			}
			
			// Calculate network latency: TTFB - server processing time
			ttfbMs := float64(downloadResult.Result.TTFB.Nanoseconds()) / 1e6
			serverTimeMs := downloadResult.Result.ServerTiming
			networkLatencyMs := ttfbMs - serverTimeMs

			if networkLatencyMs > 0 {
				measurements = append(measurements, networkLatencyMs)
			}
			
		case <-time.After(10 * time.Second):
			fmt.Printf("Timeout in latency measurement %d\n", i+1)
		}
	}
	
	if len(measurements) == 0 {
		return "", "", "", "", "", fmt.Errorf("no successful latency measurements")
	}
	
	// Use helper function that returns string values
	minStr, maxStr, avgStr, medianStr, jitterStr := calculateLatencyStatsFloat(measurements)
	return minStr, maxStr, avgStr, medianStr, jitterStr, nil
}

func calculateLatencyStatsFloat(measurements []float64) (min, max, avg, median, jitter string) {
	if len(measurements) < 10 {
		return "0 ms", "0 ms", "0 ms", "0 ms", "0 ms"
	}
	
	// Find min and max
	minVal := measurements[0]
	maxVal := measurements[0]
	for _, m := range measurements {
		if m < minVal {
			minVal = m
		}
		if m > maxVal {
			maxVal = m
		}
	}
	
	// Use stats package functions
	avgVal := stats.Average(measurements)
	medianVal := stats.Median(measurements)
	jitterVal := stats.Jitter(measurements)
	
	// Format as strings with appropriate units
	return fmt.Sprintf("%.2f ms", minVal),
		fmt.Sprintf("%.2f ms", maxVal),
		fmt.Sprintf("%.2f ms", avgVal),
		fmt.Sprintf("%.2f ms", medianVal),
		fmt.Sprintf("%.2f ms", jitterVal)
}

func GetLatency() (*Latency, error) {
	min, max, avg, median, jitter, err := MeasureLatency()
	if err != nil {
		return nil, err
	}
	
	return &Latency{
		Min:     min,
		Max:     max,
		Average: avg,
		Median:  median,
		Jitter:  jitter,
	}, nil
}


func TestDownloadSpeeds(sizes []int) ([]Speed, error) {
	var speeds []Speed
	
	for _, size := range sizes {
		speed, result, err := DownloadWithSpeed(size)
		if err != nil {
			return speeds, fmt.Errorf("error testing %d bytes: %w", size, err)
		}
		
		// Format size for display
		sizeStr := formatBytes(int64(size))
		speeds = append(speeds, Speed{
			Size:  sizeStr,
			Speed: fmt.Sprintf("%.2f Mbps", speed),
		})
		
		// Print timing info for debugging
		fmt.Printf("Downloaded %s in %v\n", sizeStr, result.Ended.Sub(result.Started))
	}
	
	return speeds, nil
}

// Helper function to format bytes
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}


func RunSpeedTest() (*Results, error) {
	fmt.Println("Starting speed test...")
	
	// Get server location data
	// fmt.Println("Fetching server locations...")
	// locations, err := FetchServerLocationData()
	// if err != nil {
	// 	return nil, fmt.Errorf("failed to fetch server locations: %w", err)
	// }
	
	// Get trace info
	fmt.Println("Fetching trace information...")
	trace, err := FetchCfCdnCgiTrace()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch trace: %w", err)
	}
	
	// Get server location from trace
	// serverLocation := "Unknown"
	// if colo, ok := trace["colo"]; ok {
	// 	if city, ok := locations[colo]; ok {
	// 		serverLocation = city
	// 	} else {
	// 		serverLocation = colo
	// 	}
	// }
	
	// Get IP from trace
	yourIP := "Unknown"
	if ip, ok := trace["ip"]; ok {
		yourIP = ip
	}
	
	// Measure latency
	fmt.Println("Measuring latency...")
	latency, err := GetLatency()
	if err != nil {
		return nil, fmt.Errorf("failed to measure latency: %w", err)
	}
	
	// Test download speeds
	fmt.Println("Testing download speeds...")
	downloadSizes := []int{
		100 * 1024,    // 100KB
		500 * 1024,    // 500KB
		1024 * 1024,   // 1MB
	}
	downloadSpeeds, err := TestDownloadSpeeds(downloadSizes)
	if err != nil {
		return nil, fmt.Errorf("failed to test download speeds: %w", err)
	}
	
	fmt.Println("Testing upload speeds...")
	uploadSizes := []int{
		100 * 1024,    // 100KB
		500 * 1024,    // 500KB
		1000 * 1024,    // 500KB

	}
	var uploadSpeeds []Speed
	
	for _, size := range uploadSizes {
		speed, _, err := UploadWithSpeed(size)
		if err != nil {
			fmt.Printf("Warning: upload test failed for %d bytes: %v\n", size, err)
			continue
		}
		
		uploadSpeeds = append(uploadSpeeds, Speed{
			Size:  formatBytes(int64(size)),
			Speed: fmt.Sprintf("%.2f Mbps", speed),
		})
	}
	
	fmt.Println("Speed test completed!")
	
	return &Results{
		// ServerLocation: serverLocation,
		YourIP:         yourIP,
		Latency:        *latency,
		DownloadSpeeds: downloadSpeeds,
		UploadSpeeds:   uploadSpeeds,
	}, nil
}
