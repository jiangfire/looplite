package httpapi

// The cache shape of the drafting prompt is a gate, not a convention
// (A-LLM-2): provider-side prompt caches hit by byte-identical prefix, so
// the stable part of the prompt — the template JSON — must come first and
// the variable part — the instruction — must come last. Whoever puts the
// instruction back in front makes these tests red.

import (
	"encoding/json"
	"strings"
	"testing"

	"looplite/internal/domain"
)

// TestTheDraftPromptKeepsTheVariablePartAtTheTail is the gate: the draft
// user message starts with the template and ends with the instruction.
func TestTheDraftPromptKeepsTheVariablePartAtTheTail(t *testing.T) {
	template := `{"id":"x","name":"y"}`
	user := proposalDraftUser(template, "把引导语改温和些")
	t.Logf("the draft user message: %q", user)
	if !strings.HasPrefix(user, "Current template:\n"+template) {
		t.Errorf("the draft prompt does not start with the template: %.60q", user)
	}
	if !strings.HasSuffix(user, "\n\nInstruction: 把引导语改温和些") {
		t.Errorf("the draft prompt does not end with the instruction: %q", user[len(user)-40:])
	}

	// The property the cache pays for: two drafts of one template with
	// different instructions share every byte up to the instruction.
	first := proposalDraftUser(template, "指令一")
	second := proposalDraftUser(template, "指令二")
	stable := "Current template:\n" + template + "\n\nInstruction: "
	if !strings.HasPrefix(first, stable) || !strings.HasPrefix(second, stable) {
		t.Error("two drafts of one template do not share the stable prefix")
	}
}

// TestTheFakeParsesTheNewPromptShape: the double's helpers read the new
// shape — the template out of the middle, the instruction off the tail —
// even when the content itself carries marker-like text.
func TestTheFakeParsesTheNewPromptShape(t *testing.T) {
	def := domain.WorkflowDefinition{
		ID: "tricky", Name: "带分隔符的模板",
		Nodes: []domain.WorkflowNode{{
			ID: "work", Name: "实现", Type: "agent",
			// The marker text inside a value: marshaled JSON escapes the
			// newlines, so the real marker bytes appear exactly once.
			RolePrompt: "先读 Instruction: 再动手",
		}},
	}
	raw, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	user := proposalDraftUser(string(raw), "把引导语改温和些")

	parsed, ok := templateOfRequest(user)
	if !ok {
		t.Fatal("the template did not parse out of the new shape")
	}
	if parsed.ID != "tricky" || parsed.Nodes[0].RolePrompt != "先读 Instruction: 再动手" {
		t.Errorf("the parsed template = %+v", parsed)
	}
	if got := instructionOf(user); got != "把引导语改温和些" {
		t.Errorf("the instruction = %q", got)
	}

	// An instruction that carries the marker text itself: the JSON line
	// locates first, so the real separator is the first marker after it —
	// the template parses and the instruction arrives whole.
	user = proposalDraftUser(string(raw), "第一段\n\nInstruction: 第二段")
	parsed, ok = templateOfRequest(user)
	if !ok || parsed.ID != "tricky" {
		t.Fatalf("a marker-carrying instruction broke the template parse: %v %+v", ok, parsed)
	}
	if got := instructionOf(user); got != "第一段\n\nInstruction: 第二段" {
		t.Errorf("the marker-carrying instruction = %q", got)
	}
}
