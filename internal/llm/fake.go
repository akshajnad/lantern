package llm

import (
	"context"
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
}

func (f *Fake) Name() string { return "fake" }

func (f *Fake) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	f.Calls.Add(1)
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
