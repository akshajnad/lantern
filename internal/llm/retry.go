package llm

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"google.golang.org/adk/v2/model"
)

// transient reports whether an error is worth retrying: rate limits, server
// overload and timeouts. Bad requests, auth and the spend cap are not.
func transient(err error) bool {
	if err == nil || errors.Is(err, ErrBudget) || errors.Is(err, context.Canceled) {
		return false
	}
	s := err.Error()
	// A daily quota (e.g. the free tier's requests-per-day) won't clear by
	// retrying for a minute; fail fast and say so.
	// OpenAI's "insufficient_quota" (no credit) is also a 429 but permanent.
	if strings.Contains(s, "PerDay") || strings.Contains(s, "per day") || strings.Contains(s, "insufficient_quota") {
		return false
	}
	for _, m := range []string{
		// genai (Gemini)
		"Error 429", "Error 500", "Error 502", "Error 503", "Error 504", "UNAVAILABLE", "RESOURCE_EXHAUSTED", "DEADLINE_EXCEEDED", "high demand",
		// openai-go: `POST "https://api.openai.com/v1/responses": 429 Too Many Requests ...`
		": 429 ", ": 500 ", ": 502 ", ": 503 ", ": 504 ", "rate_limit_exceeded", "server_error",
		"overloaded", "connection reset", "EOF"} {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

func (c *Client) callWithRetry(ctx context.Context, req *model.LLMRequest, u *Usage) (string, error) {
	retries, base := c.Retries, c.RetryBase
	if retries == 0 {
		retries = 6
	}
	if base <= 0 {
		base = 2 * time.Second
	}
	attemptTimeout := c.AttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = 45 * time.Second
	}
	var err error
	for attempt := 0; ; attempt++ {
		var text string
		actx, cancel := context.WithTimeout(ctx, attemptTimeout)
		text, err = c.call(actx, req, u)
		hung := err != nil && actx.Err() != nil && ctx.Err() == nil
		cancel()
		if hung {
			err = fmt.Errorf("attempt timed out after %s: %w", attemptTimeout, err)
		}
		if err == nil || !(hung || transient(err)) || attempt >= retries {
			if err != nil && attempt > 0 {
				err = fmt.Errorf("after %d attempts: %w", attempt+1, err)
			}
			return text, err
		}
		d := min(base<<attempt, 30*time.Second)
		d = d/2 + time.Duration(rand.Int64N(int64(d))) // jitter in [d/2, 3d/2)
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("%w (last error: %v)", ctx.Err(), err)
		case <-time.After(d):
		}
	}
}

// call runs one request, keeping only non-thought text.
func (c *Client) call(ctx context.Context, req *model.LLMRequest, u *Usage) (string, error) {
	var text strings.Builder
	for resp, err := range c.LLM.GenerateContent(ctx, req, false) {
		if err != nil {
			return "", err
		}
		if resp.ErrorMessage != "" {
			return "", fmt.Errorf("%s: %s", resp.ErrorCode, resp.ErrorMessage)
		}
		if resp.Content != nil {
			for _, p := range resp.Content.Parts {
				if p.Text != "" && !p.Thought {
					text.WriteString(p.Text)
				}
			}
		}
		if m := resp.UsageMetadata; m != nil {
			u.InputTokens = int(m.PromptTokenCount)
			u.OutputTokens = int(m.CandidatesTokenCount + m.ThoughtsTokenCount)
			if c.ReasoningInOutput {
				u.OutputTokens = int(m.CandidatesTokenCount)
			}
		}
	}
	return text.String(), nil
}
