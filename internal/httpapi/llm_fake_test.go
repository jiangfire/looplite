package httpapi

// The fake model of the self-optimization tests: scripts for the llmtest
// double that behave the way a model editing flow templates behaves — they
// read the template out of the request and apply the instruction, choosing
// their own wording and their own ids. No assertion in the tests shares a
// string with these scripts: the tests judge the semantic outcome (the risk
// verdict, the status, the version), and where text must be compared they
// read back what the double recorded as its answer.

import (
	"encoding/json"
	"strings"
	"testing"

	"looplite/internal/domain"
	"looplite/internal/llm"
	"looplite/internal/llm/llmtest"
)

// fakeLLM builds the llmtest double with the given script and a client that
// talks to it through the real llm.FromEnv path.
func fakeLLM(t *testing.T, rules ...llmtest.Rule) (*llm.Client, *llmtest.Server) {
	t.Helper()
	server := llmtest.New(t, "test-model", "", rules...)
	server.Env(t)
	client, err := llm.FromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	return client, server
}

// draftRule matches a drafting call whose instruction carries the fragment
// and answers with the template of the request, revised by edit. The edit is
// the model's behavior: what it does to a template when asked this kind of
// thing.
func draftRule(name, fragment string, edit func(*domain.WorkflowDefinition)) llmtest.Rule {
	return llmtest.Rule{
		Name: name,
		Match: func(r llmtest.Request) bool {
			return r.System == proposalDraftSystem && strings.Contains(instructionOf(r.User), fragment)
		},
		Answer: func(r llmtest.Request) string {
			def, ok := templateOfRequest(r.User)
			if !ok {
				// Not a drafting request after all: answer garbage, the
				// platform refuses it, the calling test goes red.
				return "not a definition"
			}
			edit(&def)
			raw, _ := json.Marshal(def)
			return string(raw)
		},
	}
}

// narrativeRule answers the narrative call every proposal makes. The text
// is the double's own; the tests only assert that a note arrived.
func narrativeRule() llmtest.Rule {
	return llmtest.Rule{
		Name:  "narrative",
		Match: func(r llmtest.Request) bool { return r.System == proposalNarrativeSystem },
		Answer: func(llmtest.Request) string {
			return "替身撰写的评估说明：改动只触及措辞，离线评估未标记劣化。"
		},
	}
}

// The platform builds the drafting user message as "Current template:\n" +
// the template JSON + "\n\nInstruction: " + the instruction
// (proposalDraftUser) — the stable part first, the variable part last, so a
// provider-side prompt cache hits the prefix. The JSON locates first: the
// platform marshals it with json.Marshal, which is one line with every
// newline escaped, so the template is exactly the line after the prefix and
// the first marker after that line is the real separator — an instruction
// that carries the marker text itself still arrives whole.

// instructionOf reads the instruction out of a drafting request.
func instructionOf(user string) string {
	const prefix = "Current template:\n"
	const marker = "\n\nInstruction: "
	if !strings.HasPrefix(user, prefix) {
		return user
	}
	if _, instruction, found := strings.Cut(user[len(prefix):], marker); found {
		return instruction
	}
	return ""
}

// templateOfRequest reads the current template out of a drafting request:
// the single JSON line after the "Current template:\n" prefix.
func templateOfRequest(user string) (domain.WorkflowDefinition, bool) {
	const prefix = "Current template:\n"
	if !strings.HasPrefix(user, prefix) {
		return domain.WorkflowDefinition{}, false
	}
	line, _, _ := strings.Cut(user[len(prefix):], "\n")
	var def domain.WorkflowDefinition
	if err := json.Unmarshal([]byte(line), &def); err != nil {
		return domain.WorkflowDefinition{}, false
	}
	return def, true
}
