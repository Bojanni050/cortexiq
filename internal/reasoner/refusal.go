// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"errors"

	"github.com/openai/openai-go"
)

// IsContentRefusal reports whether the provider refused the prompt itself under
// its content policy. Sending the same texts again gets the same answer, unlike
// a rate limit, a bad key or an outage, so a caller should not keep retrying.
func IsContentRefusal(err error) bool {
	var api *openai.Error
	if !errors.As(err, &api) {
		return false
	}
	switch api.Code {
	case "content_policy_refused", "content_policy_violation", "content_filter":
		return true
	}
	return false
}
