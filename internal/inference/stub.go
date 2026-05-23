package inference

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type StubProvider struct{}

func NewStubProvider() *StubProvider {
	return &StubProvider{}
}

func (s *StubProvider) Analyze(ctx context.Context, input AnalysisInput) (*AnalysisResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	result := &AnalysisResult{
		Provider:       input.Provider,
		RawMediaRemote: false,
		AdvisoryOnly:   true,
	}

	label := strings.TrimSpace(input.Metadata["label"])
	durationValue := strings.TrimSpace(input.Metadata["duration"])
	duration, err := strconv.Atoi(durationValue)
	if label == "" || err != nil || duration < 0 {
		result.Error = "metadata must include label and non-negative integer duration"
		return result, nil
	}

	result.Labels = []string{label}
	result.ObservedDurationSeconds = duration

	switch {
	case label == "fussiness" && duration >= 600:
		result.Confidence = 0.85
		result.Summary = "Sustained fussiness detected"
	case label == "crying" && duration >= 600:
		result.Confidence = 0.90
		result.Summary = "Sustained crying detected"
	default:
		result.Confidence = 0.30
		result.Summary = fmt.Sprintf("Observation: %s", label)
	}

	return result, nil
}

func (s *StubProvider) Capabilities() []Capability {
	return []Capability{CapabilityText}
}
