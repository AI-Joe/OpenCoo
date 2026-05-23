package inference

import (
	"context"
	"errors"
	"strings"
)

type Capability string

const (
	CapabilityText   Capability = "text"
	CapabilityVision Capability = "vision"
	CapabilityAudio  Capability = "audio"
)

type Provider interface {
	Analyze(ctx context.Context, input AnalysisInput) (*AnalysisResult, error)
	Capabilities() []Capability
}

type AnalysisInput struct {
	ClipID   string
	Metadata map[string]string
	MediaURL string
	Provider string
}

type AnalysisResult struct {
	Labels                  []string
	ObservedDurationSeconds int
	Confidence              float64
	Summary                 string
	Provider                string
	RawMediaRemote          bool
	AdvisoryOnly            bool
	Error                   string
}

var ErrRawMediaRemote = errors.New("raw media cannot be sent to remote providers")

func ValidateRemoteInput(input AnalysisInput) error {
	if strings.EqualFold(strings.TrimSpace(input.Provider), "remote") && strings.TrimSpace(input.MediaURL) != "" {
		return ErrRawMediaRemote
	}
	return nil
}
