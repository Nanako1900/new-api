package controller

import (
	_ "embed"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// codexBaseInstructions is the generic Codex agent prompt, copied unmodified from
// openai/codex tag rust-v0.174.0-alpha.17, codex-rs/models-manager/prompt.md
// https://github.com/openai/codex/blob/rust-v0.174.0-alpha.17/codex-rs/models-manager/prompt.md
// Copyright 2025 OpenAI, licensed under Apache-2.0; see NOTICE and THIRD-PARTY-LICENSES.md.
// .gitattributes keeps the file LF on every checkout.
//
//go:embed codex_catalog_prompt.md
var codexBaseInstructions string

// geminiChatModelPattern matches Gemini chat model IDs such as gemini-4-neon or gemini-3.8-flash.
var geminiChatModelPattern = regexp.MustCompile(`^gemini-(\d+(?:\.\d+)*)(?:-([a-z]+))?$`)

var geminiNonChatSuffixes = []string{"image", "tts", "embedding", "live", "audio"}

type codexReasoningLevel struct {
	Effort      string `json:"effort"`
	Description string `json:"description"`
}

type codexTruncationPolicy struct {
	Mode  string `json:"mode"`
	Limit int    `json:"limit"`
}

// codexCatalogModel is one entry of the model catalog Codex reads from the
// `models` field of GET /v1/models?client_version=...; Codex discards the whole
// catalog when any required field is missing.
type codexCatalogModel struct {
	Slug                       string                `json:"slug"`
	DisplayName                string                `json:"display_name"`
	Description                string                `json:"description"`
	DefaultReasoningLevel      string                `json:"default_reasoning_level"`
	SupportedReasoningLevels   []codexReasoningLevel `json:"supported_reasoning_levels"`
	ShellType                  string                `json:"shell_type"`
	Visibility                 string                `json:"visibility"`
	SupportedInAPI             bool                  `json:"supported_in_api"`
	Priority                   int                   `json:"priority"`
	BaseInstructions           string                `json:"base_instructions"`
	SupportsReasoningSummaries bool                  `json:"supports_reasoning_summaries"`
	SupportVerbosity           bool                  `json:"support_verbosity"`
	ApplyPatchToolType         string                `json:"apply_patch_tool_type"`
	TruncationPolicy           codexTruncationPolicy `json:"truncation_policy"`
	SupportsParallelToolCalls  bool                  `json:"supports_parallel_tool_calls"`
	ContextWindow              int                   `json:"context_window"`
	ExperimentalSupportedTools []string              `json:"experimental_supported_tools"`
	InputModalities            []string              `json:"input_modalities"`
}

// codexGeminiModelCatalog builds the Codex model catalog for a key whose usable
// models are only Gemini chat models. The catalog replaces Codex's built-in
// menu, so it returns nil when the key can use any gpt-* or codex-* model, or
// has no Gemini chat model.
func codexGeminiModelCatalog(modelNames []string) []codexCatalogModel {
	type geminiChatModel struct {
		slug        string
		displayName string
		version     []int
		suffix      string
	}

	candidates := make([]geminiChatModel, 0, len(modelNames))
	for _, modelName := range modelNames {
		if strings.HasPrefix(modelName, "gpt-") || strings.HasPrefix(modelName, "codex-") {
			return nil
		}
		match := geminiChatModelPattern.FindStringSubmatch(modelName)
		if match == nil || slices.Contains(geminiNonChatSuffixes, match[2]) {
			continue
		}
		versionText, suffix := match[1], match[2]
		var version []int
		for part := range strings.SplitSeq(versionText, ".") {
			// Atoi clamps an out-of-range number, which still sorts deterministically.
			number, _ := strconv.Atoi(part)
			version = append(version, number)
		}
		displayName := "Gemini " + versionText
		if suffix != "" {
			displayName += " " + strings.ToUpper(suffix[:1]) + suffix[1:]
		}
		candidates = append(candidates, geminiChatModel{
			slug:        modelName,
			displayName: displayName,
			version:     version,
			suffix:      suffix,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	slices.SortFunc(candidates, func(a, b geminiChatModel) int {
		aNeon, bNeon := a.suffix == "neon", b.suffix == "neon"
		if aNeon != bNeon {
			if aNeon {
				return -1
			}
			return 1
		}
		if order := slices.Compare(b.version, a.version); order != 0 {
			return order
		}
		return strings.Compare(a.slug, b.slug)
	})

	catalog := make([]codexCatalogModel, 0, len(candidates))
	for i, candidate := range candidates {
		catalog = append(catalog, codexCatalogModel{
			Slug:                  candidate.slug,
			DisplayName:           candidate.displayName,
			Description:           "Gemini via MeowAPI",
			DefaultReasoningLevel: "high",
			SupportedReasoningLevels: []codexReasoningLevel{
				{Effort: "low", Description: "Low"},
				{Effort: "medium", Description: "Medium"},
				{Effort: "high", Description: "High"},
			},
			ShellType:                  "shell_command",
			Visibility:                 "list",
			SupportedInAPI:             true,
			Priority:                   i + 1,
			BaseInstructions:           codexBaseInstructions,
			SupportsReasoningSummaries: true,
			SupportVerbosity:           false,
			ApplyPatchToolType:         "freeform",
			TruncationPolicy:           codexTruncationPolicy{Mode: "tokens", Limit: 10000},
			SupportsParallelToolCalls:  true,
			ContextWindow:              272000,
			ExperimentalSupportedTools: []string{},
			InputModalities:            []string{"text", "image"},
		})
	}
	return catalog
}
