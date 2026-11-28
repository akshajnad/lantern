package llm

import (
	"context"
	"errors"
	"iter"
	"sync/atomic"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/model"
)

// Fake is a scripted model.LLM for tests and dry runs. Reply receives the
// user prompt and returns the model's text.
type Fake struct {
	Reply        func(prompt string) string
	Thought      string // emitted as a thought part (must be ignored)
	InputTokens  int32
	OutputTokens int32
	Calls        atomic.Int32
	// FailFirst makes the first N calls fail with FailWith (default a 503).
	FailFirst int32
	FailWith  error
	// Hang makes every call block until its context is done (an overloaded model).
	Hang bool
}

func (f *Fake) Name() string { return "fake" }

func (f *Fake) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	if f.Hang {
		f.Calls.Add(1)
		return func(yield func(*model.LLMResponse, error) bool) { <-ctx.Done(); yield(nil, ctx.Err()) }
	}
	if n := f.Calls.Add(1); n <= f.FailFirst {
		err := f.FailWith
		if err == nil {
			err = errors.New("Error 503, Message: This model is currently experiencing high demand., Status: UNAVAILABLE") //nolint:staticcheck // mirrors the genai error text verbatim
		}
		return func(yield func(*model.LLMResponse, error) bool) { yield(nil, err) }
	}
	prompt := ""
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			prompt += p.Text
		}
	}
	return func(yield func(*model.LLMResponse, error) bool) {
		parts := []*genai.Part{}
		if f.Thought != "" {
			parts = append(parts, &genai.Part{Text: f.Thought, Thought: true})
		}
		parts = append(parts, &genai.Part{Text: f.Reply(prompt)})
		yield(&model.LLMResponse{
			Content:       &genai.Content{Role: genai.RoleModel, Parts: parts},
			UsageMetadata: &genai.GenerateContentResponseUsageMetadata{PromptTokenCount: f.InputTokens, CandidatesTokenCount: f.OutputTokens},
		}, nil)
	}
}
