// SPDX-License-Identifier: MIT

package s3stream

import (
	"strconv"
	"strings"
	"time"
)

const (
	defaultAWSRegion     = "us-east-1"
	autoRegion           = "auto"
	defaultNumberThread  = 50
	minNumberThread      = 1
	maxNumberThread      = 5000
	fallbackNumberThread = 2
)

// parseMetadata reads comma-separated key=value pairs.
// It skips an empty key and a pair without "=".
func parseMetadata(value string) map[string]string {
	out := make(map[string]string)
	for _, pair := range strings.Split(value, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		key, item, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(item)
	}
	return out
}

// parseTimeout reads the timeout value.
// It uses the fallback value when timeout is empty.
// A bad value or a negative value gives no timeout.
func parseTimeout(value string, fallback string) time.Duration {
	if strings.TrimSpace(value) != "" {
		return parseSeconds(value)
	}
	return parseSeconds(fallback)
}

func parseSeconds(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// listDeadlinePassed shows that a soft list deadline passed.
func listDeadlinePassed(start time.Time, now time.Time, timeout time.Duration) bool {
	return timeout > 0 && now.Sub(start) > timeout
}

// parseNumberThread reads the copy worker count.
// The default is 50. A value outside the bounds gives 2.
func parseNumberThread(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultNumberThread
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		return defaultNumberThread
	}
	if number < minNumberThread || number > maxNumberThread {
		return fallbackNumberThread
	}
	return number
}

// normalizeRegion maps a bucket location to an AWS region.
func normalizeRegion(value string) string {
	value = strings.TrimSpace(value)
	switch value {
	case "":
		return defaultAWSRegion
	case "EU":
		return "eu-west-1"
	default:
		return value
	}
}

// defaultRegionForEndpoint gives the base region for an empty region setting.
func defaultRegionForEndpoint(endpoint string) string {
	endpoint = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(endpoint), "/"))
	if strings.HasSuffix(endpoint, ".cloudflarestorage.com") {
		return autoRegion
	}
	return defaultAWSRegion
}

// pathStyleEnabled keeps path-style addressing on by default.
// An existing path_style key can turn it off.
func pathStyleEnabled(params map[string]string) bool {
	value, ok := params["path_style"]
	if !ok || strings.TrimSpace(value) == "" {
		return true
	}
	return parseBool(value)
}

func parseBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "on", "true", "yes":
		return true
	default:
		return false
	}
}
