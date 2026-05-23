package inference

import (
	"context"
	"errors"
	"testing"
)

func TestStubProviderFussiness600Seconds(t *testing.T) {
	provider := NewStubProvider()

	result, err := provider.Analyze(context.Background(), AnalysisInput{
		Provider: "stub",
		Metadata: map[string]string{
			"label":    "fussiness",
			"duration": "600",
		},
	})
	if err != nil {
		t.Fatalf("Analyze returned error: %v", err)
	}
	if result == nil {
		t.Fatal("Analyze returned nil result")
	}
	if result.Error != "" {
		t.Fatalf("result.Error = %q, want empty", result.Error)
	}
	if !result.AdvisoryOnly {
		t.Fatal("AdvisoryOnly = false, want true")
	}
	if result.RawMediaRemote {
		t.Fatal("RawMediaRemote = true, want false")
	}
	if result.Provider != "stub" {
		t.Fatalf("Provider = %q, want stub", result.Provider)
	}
	if len(result.Labels) != 1 || result.Labels[0] != "fussiness" {
		t.Fatalf("Labels = %v, want [fussiness]", result.Labels)
	}
	if result.ObservedDurationSeconds != 600 {
		t.Fatalf("ObservedDurationSeconds = %d, want 600", result.ObservedDurationSeconds)
	}
	if result.Confidence != 0.85 {
		t.Fatalf("Confidence = %v, want 0.85", result.Confidence)
	}
	if result.Summary != "Sustained fussiness detected" {
		t.Fatalf("Summary = %q, want sustained fussiness summary", result.Summary)
	}
}

func TestStubProviderCrying600Seconds(t *testing.T) {
	provider := NewStubProvider()

	result, err := provider.Analyze(context.Background(), AnalysisInput{
		Provider: "stub",
		Metadata: map[string]string{
			"label":    "crying",
			"duration": "600",
		},
	})
	if err != nil {
		t.Fatalf("Analyze returned error: %v", err)
	}
	if result == nil {
		t.Fatal("Analyze returned nil result")
	}
	if result.Error != "" {
		t.Fatalf("result.Error = %q, want empty", result.Error)
	}
	if !result.AdvisoryOnly {
		t.Fatal("AdvisoryOnly = false, want true")
	}
	if result.RawMediaRemote {
		t.Fatal("RawMediaRemote = true, want false")
	}
	if len(result.Labels) != 1 || result.Labels[0] != "crying" {
		t.Fatalf("Labels = %v, want [crying]", result.Labels)
	}
	if result.ObservedDurationSeconds != 600 {
		t.Fatalf("ObservedDurationSeconds = %d, want 600", result.ObservedDurationSeconds)
	}
	if result.Confidence != 0.90 {
		t.Fatalf("Confidence = %v, want 0.90", result.Confidence)
	}
	if result.Summary != "Sustained crying detected" {
		t.Fatalf("Summary = %q, want sustained crying summary", result.Summary)
	}
}

func TestValidateRemoteInputRejectsMediaURLForRemoteProvider(t *testing.T) {
	err := ValidateRemoteInput(AnalysisInput{
		Provider: "remote",
		MediaURL: "https://example.invalid/clip.mp4",
	})
	if !errors.Is(err, ErrRawMediaRemote) {
		t.Fatalf("ValidateRemoteInput error = %v, want ErrRawMediaRemote", err)
	}
}

func TestStubProviderMalformedMetadataReturnsErrorResult(t *testing.T) {
	provider := NewStubProvider()

	result, err := provider.Analyze(context.Background(), AnalysisInput{
		Provider: "stub",
		Metadata: map[string]string{
			"label":    "fussiness",
			"duration": "not-a-number",
		},
	})
	if err != nil {
		t.Fatalf("Analyze returned error: %v", err)
	}
	if result == nil {
		t.Fatal("Analyze returned nil result")
	}
	if result.Error == "" {
		t.Fatal("result.Error is empty, want metadata error")
	}
	if !result.AdvisoryOnly {
		t.Fatal("AdvisoryOnly = false, want true")
	}
	if result.RawMediaRemote {
		t.Fatal("RawMediaRemote = true, want false")
	}
}

func TestStubProviderCancelledContextReturnsError(t *testing.T) {
	provider := NewStubProvider()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := provider.Analyze(ctx, AnalysisInput{
		Provider: "stub",
		Metadata: map[string]string{
			"label":    "crying",
			"duration": "600",
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Analyze error = %v, want context.Canceled", err)
	}
	if result != nil {
		t.Fatalf("result = %#v, want nil", result)
	}
}
