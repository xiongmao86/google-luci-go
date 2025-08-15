// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package genai provides LLM-powered analysis for compile failure bisection.
package genai

import (
	"context"
	"strings"

	"google.golang.org/genai"

	"go.chromium.org/luci/common/errors"
)

type Client struct {
	client *genai.Client
}

func NewClient(ctx context.Context, cloudProject string) (*Client, error) {
	location := "us-central1" // Default location for Vertex AI
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Project:  cloudProject,
		Location: location,
		Backend:  genai.BackendVertexAI,
	})
	if err != nil {
		return nil, errors.Fmt("failed to create genai client: %w", err)
	}

	return &Client{
		client: client,
	}, nil
}

func (c *Client) GenerateContent(ctx context.Context, prompt string) (string, error) {
	if c == nil {
		return "", errors.New("GenAI client is nil")
	}

	// Generate content with a config
	result, err := c.client.Models.GenerateContent(
		ctx,
		"gemini-2.5-pro",
		genai.Text(prompt),
		&genai.GenerateContentConfig{
			Temperature:     genai.Ptr[float32](0.1), // Low temperature for more deterministic output
			MaxOutputTokens: 100,
		},
	)
	if err != nil {
		return "", errors.Fmt("failed to generate content: %w", err)
	}

	// Extract text from the response
	responseText := result.Text()
	if responseText == "" {
		return "", errors.New("empty response from GenAI")
	}
	responseText = strings.TrimSpace(responseText)

	return responseText, nil
}
