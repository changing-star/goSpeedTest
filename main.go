package main

import (
	"fmt"
	"example.com/lib"
)

func main() {
	// Run complete test
	results, err := lib.RunSpeedTest()
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	
	// Print results
	fmt.Printf("\n=== Speed Test Results ===\n")
	// fmt.Printf("Server Location: %s\n", results.ServerLocation)
	fmt.Printf("Your IP: %s\n\n", results.YourIP)
	
	fmt.Printf("Latency:\n")
	fmt.Printf("  Min:     %s\n", results.Latency.Min)
	fmt.Printf("  Max:     %s\n", results.Latency.Max)
	fmt.Printf("  Average: %s\n", results.Latency.Average)
	fmt.Printf("  Median:  %s\n", results.Latency.Median)
	fmt.Printf("  Jitter:  %s\n\n", results.Latency.Jitter)
	
	fmt.Printf("Download Speeds:\n")
	for _, speed := range results.DownloadSpeeds {
		fmt.Printf("  %s: %s\n", speed.Size, speed.Speed)
	}
	
	if len(results.UploadSpeeds) > 0 {
		fmt.Printf("\nUpload Speeds:\n")
		for _, speed := range results.UploadSpeeds {
			fmt.Printf("  %s: %s\n", speed.Size, speed.Speed)
		}
	}
}