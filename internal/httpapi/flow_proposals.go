package httpapi

// The self-optimization loop over HTTP (A3): a human asks for a template
// change, the platform drafts it with the LLM client, grades it with the
// rule engine and the offline evaluation, and either takes effect inside the
// hard constraints or waits for the human verdict. The LLM never writes a
// template version — the effect paths here all run through the store.

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/workflow"

	"github.com/gin-gonic/gin"
)

// create asks for one proposal: the platform drafts the whole definition,
// grades it and files the record.
func (h *flowHandlers) createProposal(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		TemplateID  string `json:"templateId"`
		Instruction string `json:"instruction"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	if strings.TrimSpace(body.Instruction) == "" {
		fail(c, apperr.New(apperr.Invalid, "instruction is required"))
		return
	}
	if !h.llm.Configured() {
		fail(c, apperr.New(apperr.Unavailable, "the llm client is not configured: set LOOPLITE_LLM_BASE_URL and LOOPLITE_LLM_MODEL"))
		return
	}
	template, found := h.store.FlowTemplate(strings.TrimSpace(body.TemplateID))
	if !found {
		fail(c, apperr.New(apperr.NotFound, "no such flow template"))
		return
	}

	// One use of the client: draft the proposed definition.
	drafted, err := h.draftDefinition(c.Request.Context(), template, body.Instruction)
	if err != nil {
		failErr(c, err)
		return
	}
	drafted.ID = template.ID
	drafted.Version = 0
	if err := workflow.ValidateTemplate(drafted); err != nil {
		fail(c, apperr.Newf(apperr.Invalid, "the draft does not validate: %v", err))
		return
	}

	verdict := workflow.ClassifyRisk(template, drafted)
	baseline := h.store.TemplateBaseline(template.ID)
	evaluation := workflow.OfflineEvaluate(template, drafted, baseline)
	// The second use of the client: narrate the evaluation. Its failure
	// costs the note, never the verdict.
	if note, _, err := h.llm.Complete(c.Request.Context(),
		proposalNarrativeSystem, proposalNarrativeUser(template, drafted, evaluation)); err == nil {
		evaluation.Note = note
	}

	proposal := domain.TemplateProposal{
		TemplateID:    template.ID,
		BaseVersion:   template.Version,
		Instruction:   body.Instruction,
		NewDefinition: drafted,
		Risk:          verdict,
		Evaluation:    evaluation,
		Baseline:      baseline,
		Status:        domain.ProposalPending,
		ProposedBy:    who.LoginName,
	}
	switch {
	case verdict.Level == domain.RiskHigh:
		proposal.StatusReason = domain.ReasonRiskHigh
	case !h.store.TemplateSampleSufficient(template.ID):
		proposal.StatusReason = domain.ReasonSampleInsufficent
	case evaluation.Verdict != "pass":
		proposal.StatusReason = domain.ReasonOfflineEvalFailed
	case h.store.AutoEffectCooldownActive(template.ID, time.Now().UTC()):
		proposal.StatusReason = domain.ReasonFrequencyLimit
	default:
		// The whitelist change on a well-sampled template takes effect on
		// its own; the store re-checks the cooldown inside the transaction.
	}
	stored, err := h.store.PutTemplateProposal(proposal)
	if err != nil {
		failErr(c, err)
		return
	}
	if proposal.StatusReason == "" {
		effected, err := h.store.AutoEffectTemplateProposal(stored.ID, time.Now().UTC())
		if err != nil {
			failErr(c, err)
			return
		}
		stored = effected
	}
	c.JSON(http.StatusCreated, gin.H{"proposal": stored})
}

// draftDefinition asks the client for the whole proposed definition.
func (h *flowHandlers) draftDefinition(ctx context.Context, template domain.WorkflowDefinition, instruction string) (domain.WorkflowDefinition, error) {
	current, _ := json.Marshal(template)
	answer, _, err := h.llm.Complete(ctx, proposalDraftSystem, proposalDraftUser(string(current), instruction))
	if err != nil {
		return domain.WorkflowDefinition{}, apperr.Newf(apperr.Upstream, "the llm client failed to draft: %v", err)
	}
	var drafted domain.WorkflowDefinition
	if err := json.Unmarshal([]byte(stripJSONFences(answer)), &drafted); err != nil {
		return domain.WorkflowDefinition{}, apperr.Newf(apperr.Upstream, "the llm answer is not a definition: %v", err)
	}
	return drafted, nil
}

// stripJSONFences removes the markdown fence a model may wrap its JSON in.
func stripJSONFences(answer string) string {
	text := strings.TrimSpace(answer)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	return strings.TrimSpace(text)
}

// listProposals answers the ledger, newest first.
func (h *flowHandlers) listProposals(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"proposals": h.store.TemplateProposals(c.Query("templateId"))})
}

// getProposal reads one proposal with its full history.
func (h *flowHandlers) getProposal(c *gin.Context) {
	proposal, found := h.store.TemplateProposal(c.Param("id"))
	if !found {
		fail(c, apperr.New(apperr.NotFound, "no such proposal"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"proposal": proposal})
}

// decideProposal files the human verdict; adopt publishes in the store.
func (h *flowHandlers) decideProposal(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	proposal, err := h.store.DecideTemplateProposal(c.Param("id"), body.Decision, who.LoginName, body.Note, time.Now().UTC())
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"proposal": proposal})
}

// rollbackProposal moves the template back to the version the proposal
// started from, while that proposal's version is still the current one.
func (h *flowHandlers) rollbackProposal(c *gin.Context) {
	who := mustCaller(c)
	proposal, err := h.store.RollbackTemplateProposal(c.Param("id"), "manual:"+who.LoginName, time.Now().UTC())
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"proposal": proposal})
}

// The two prompts. The drafting prompt fixes the output contract: one JSON
// definition, the same template id, nothing else.
const proposalDraftSystem = `You optimize the flow templates of a work dispatcher. You receive one flow template as JSON and one instruction. You answer with the complete revised flow template as one JSON object, nothing else: no prose, no markdown fence. Keep the template id unchanged. Never add, remove or re-judge acceptance conditions, gates or required resources unless the instruction demands it — such changes are graded high risk and wait for a human anyway.`

// proposalDraftUser puts the stable part first and the variable part last:
// the system prompt and the template JSON form a byte-identical prefix
// across the drafts of one template, so a provider-side prompt cache
// (OpenAI, DeepSeek, Moonshot — all prefix-based) hits it; only the
// instruction at the tail is billed in full. The content is the same as it
// ever was — only the order serves the cache.
func proposalDraftUser(current, instruction string) string {
	return "Current template:\n" + current + "\n\nInstruction: " + instruction
}

const proposalNarrativeSystem = `You write one short paragraph for a change record. You receive a flow template diff summary. State in plain sentences what the change touches and what the offline evaluation flagged, if anything.`

func proposalNarrativeUser(template, drafted domain.WorkflowDefinition, evaluation domain.ProposalEvaluation) string {
	findings, _ := json.Marshal(evaluation.Findings)
	return "Template: " + template.ID + " v" + strconv.Itoa(template.Version) +
		". Evaluation verdict: " + evaluation.Verdict +
		", findings: " + string(findings) +
		". Nodes " + strconv.Itoa(len(template.Nodes)) + "->" + strconv.Itoa(len(drafted.Nodes)) + "."
}
