// SPDX-License-Identifier: MIT

package s3stream

import (
	"maps"
	"testing"
	"time"
)

func TestParseMetadataReadsPairs(t *testing.T) {
	got := parseMetadata("file-owner=1000, file-group=1000, empty=, flag, =bad")
	want := map[string]string{
		"file-owner": "1000",
		"file-group": "1000",
		"empty":      "",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("parseMetadata returned %v, want %v", got, want)
	}
}

func TestParseMetadataHandlesBlankValue(t *testing.T) {
	got := parseMetadata("   ")
	if len(got) != 0 {
		t.Fatalf("parseMetadata returned %v, want an empty map", got)
	}
}

func TestParseTimeoutUsesTimeoutFirst(t *testing.T) {
	got := parseTimeout("12", "30")
	if got != 12*time.Second {
		t.Fatalf("parseTimeout returned %v, want 12s", got)
	}
}

func TestParseTimeoutUsesFallback(t *testing.T) {
	got := parseTimeout("", "30")
	if got != 30*time.Second {
		t.Fatalf("parseTimeout returned %v, want 30s", got)
	}
}

func TestParseTimeoutHandlesNoValues(t *testing.T) {
	if got := parseTimeout("", ""); got != 0 {
		t.Fatalf("parseTimeout returned %v, want 0", got)
	}
}

func TestParseTimeoutHandlesBadValue(t *testing.T) {
	if got := parseTimeout("not-a-number", "30"); got != 0 {
		t.Fatalf("parseTimeout returned %v, want 0", got)
	}
	if got := parseTimeout("-1", "30"); got != 0 {
		t.Fatalf("parseTimeout returned %v, want 0", got)
	}
}

func TestParseNumberThreadHandlesValues(t *testing.T) {
	tests := []struct {
		value string
		want  int
	}{
		{value: "", want: 50},
		{value: "not-a-number", want: 50},
		{value: "0", want: 2},
		{value: "1", want: 1},
		{value: "12", want: 12},
		{value: "5000", want: 5000},
		{value: "5001", want: 2},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			if got := parseNumberThread(test.value); got != test.want {
				t.Fatalf("parseNumberThread returned %d, want %d", got, test.want)
			}
		})
	}
}

func TestNormalizeRegionMapsLegacyValues(t *testing.T) {
	tests := []struct {
		value string
		want  string
	}{
		{value: "", want: "us-east-1"},
		{value: "EU", want: "eu-west-1"},
		{value: "auto", want: "auto"},
		{value: " us-west-2 ", want: "us-west-2"},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			if got := normalizeRegion(test.value); got != test.want {
				t.Fatalf("normalizeRegion returned %q, want %q", got, test.want)
			}
		})
	}
}

func TestDefaultRegionForEndpoint(t *testing.T) {
	if got := defaultRegionForEndpoint("https://account.r2.cloudflarestorage.com"); got != "auto" {
		t.Fatalf("defaultRegionForEndpoint returned %q, want auto", got)
	}
	if got := defaultRegionForEndpoint("https://s3.example.com"); got != "us-east-1" {
		t.Fatalf("defaultRegionForEndpoint returned %q, want us-east-1", got)
	}
}

func TestPathStyleEnabled(t *testing.T) {
	if !pathStyleEnabled(map[string]string{}) {
		t.Fatal("pathStyleEnabled returned false, want true")
	}
	if !pathStyleEnabled(map[string]string{"path_style": ""}) {
		t.Fatal("pathStyleEnabled returned false, want true")
	}
	if pathStyleEnabled(map[string]string{"path_style": "false"}) {
		t.Fatal("pathStyleEnabled returned true, want false")
	}
	if !pathStyleEnabled(map[string]string{"path_style": "true"}) {
		t.Fatal("pathStyleEnabled returned false, want true")
	}
}

func TestListDeadlinePassed(t *testing.T) {
	start := time.Unix(0, 0)
	if listDeadlinePassed(start, start.Add(time.Second), 0) {
		t.Fatal("listDeadlinePassed returned true for no timeout")
	}
	if listDeadlinePassed(start, start.Add(time.Second), time.Second) {
		t.Fatal("listDeadlinePassed returned true at the deadline")
	}
	if !listDeadlinePassed(start, start.Add(2*time.Second), time.Second) {
		t.Fatal("listDeadlinePassed returned false after the deadline")
	}
}
