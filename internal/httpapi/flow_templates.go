package httpapi

// The flow-template surface of the process domain: the read-only catalog of
// published templates. Versioned writes go through proposal review (A3); a
// plain publish stays a store-level operation for tests and operators.

import (
	"net/http"
	"strings"

	"looplite/internal/llm"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// flowHandlers serves the process domain over HTTP: the template catalog and
// the self-optimization proposals (A3).
type flowHandlers struct {
	store *repo.Store
	// llm drafts proposals and narrates their evaluation. An unconfigured
	// client refuses proposal creation with a clear error.
	llm *llm.Client
}

func newFlowHandlers(store *repo.Store, client *llm.Client) *flowHandlers {
	return &flowHandlers{store: store, llm: client}
}

// flowNodeSummary is the node digest of a template: what a template picker
// needs, not the whole definition.
type flowNodeSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	Gates         int    `json:"gates"`
	Acceptance    int    `json:"acceptance"`
	Resources     int    `json:"resources"`
	HasManualGate bool   `json:"hasManualGate"`
}

// flowTemplateSummary is one catalog entry: the current version number and a
// node digest.
type flowTemplateSummary struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Version        int               `json:"version"`
	Description    string            `json:"description,omitempty"`
	MetricCategory string            `json:"metricCategory,omitempty"`
	SOPLane        string            `json:"sopLane,omitempty"`
	Nodes          []flowNodeSummary `json:"nodes"`
}

// list answers the read-only catalog of flow templates: the current version
// of every published template with a node summary (规格五修正案, A3).
func (h *flowHandlers) list(c *gin.Context) {
	templates := h.store.FlowTemplates()
	out := make([]flowTemplateSummary, 0, len(templates))
	for _, def := range templates {
		summary := flowTemplateSummary{
			ID: def.ID, Name: def.Name, Version: def.Version,
			Description: def.Description, MetricCategory: def.MetricCategory, SOPLane: def.SOPLane,
			Nodes: make([]flowNodeSummary, 0, len(def.Nodes)),
		}
		for _, node := range def.Nodes {
			manual := false
			for _, gate := range node.Gates {
				if strings.EqualFold(strings.TrimSpace(gate.Mode), "manual") ||
					node.Type == "approval" {
					manual = true
					break
				}
			}
			summary.Nodes = append(summary.Nodes, flowNodeSummary{
				ID: node.ID, Name: node.Name, Type: node.Type,
				Gates: len(node.Gates), Acceptance: len(node.Acceptance),
				Resources: len(node.RequiredResources), HasManualGate: manual,
			})
		}
		out = append(out, summary)
	}
	c.JSON(http.StatusOK, gin.H{"flowTemplates": out})
}
