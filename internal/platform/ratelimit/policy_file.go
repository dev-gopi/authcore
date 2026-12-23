package ratelimit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
)

type policyFile struct {
	Policies []policyFileEntry `json:"policies"`
}

type policyFileEntry struct {
	Name        string                `json:"name"`
	FailureMode FailureMode           `json:"failure_mode"`
	Dimensions  []policyFileDimension `json:"dimensions"`
}

type policyFileDimension struct {
	Dimension           Dimension `json:"dimension"`
	Requests            int       `json:"requests"`
	Window              string    `json:"window"`
	Burst               int       `json:"burst"`
	Required            bool      `json:"required"`
	MaxProgressiveDelay string    `json:"max_progressive_delay,omitempty"`
}

// LoadPoliciesFromFile loads bounded JSON policy configuration, rejects
// unknown fields and validates the complete registry before returning it.
func LoadPoliciesFromFile(path string) ([]Policy, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("rate limit policy file path is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open rate limit policy file: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat rate limit policy file: %w", err)
	}
	if info.Size() > 128*1024 {
		return nil, errors.New("rate limit policy file exceeds 128 KiB")
	}

	decoder := json.NewDecoder(io.LimitReader(file, 128*1024))
	decoder.DisallowUnknownFields()
	var document policyFile
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode rate limit policy file: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("rate limit policy file must contain exactly one JSON value")
	}
	if len(document.Policies) == 0 || len(document.Policies) > 128 {
		return nil, errors.New("rate limit policy file must contain 1 to 128 policies")
	}

	policies := make([]Policy, 0, len(document.Policies))
	for _, entry := range document.Policies {
		policy := Policy{Name: entry.Name, FailureMode: entry.FailureMode}
		for _, configured := range entry.Dimensions {
			window, err := time.ParseDuration(configured.Window)
			if err != nil {
				return nil, fmt.Errorf("policy %q dimension %q has an invalid window", entry.Name, configured.Dimension)
			}
			maxDelay := time.Duration(0)
			if configured.MaxProgressiveDelay != "" {
				maxDelay, err = time.ParseDuration(configured.MaxProgressiveDelay)
				if err != nil {
					return nil, fmt.Errorf("policy %q dimension %q has an invalid progressive delay", entry.Name, configured.Dimension)
				}
			}
			policy.Dimensions = append(policy.Dimensions, DimensionPolicy{
				Dimension:           configured.Dimension,
				Rule:                cache.RateLimitRule{Requests: configured.Requests, Window: window, Burst: configured.Burst},
				Required:            configured.Required,
				MaxProgressiveDelay: maxDelay,
			})
		}
		policies = append(policies, policy)
	}
	if _, err := NewRegistry(policies); err != nil {
		return nil, fmt.Errorf("validate rate limit policy file: %w", err)
	}
	return policies, nil
}
