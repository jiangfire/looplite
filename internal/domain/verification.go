package domain

import (
	"fmt"
	"strings"
)

// Gate scopes decide where the agent has to run the commands of a gate.
// A workspace-scoped check runs in the agent's own working copy; a
// repositories-scoped check inspects the checked-out repositories.
const (
	VerificationScopeWorkspace    = "workspace"
	VerificationScopeRepositories = "repositories"
)

// commandHasContent reports whether the gate names at least one check.
func commandHasContent(gate VerificationGate) bool {
	for _, command := range gate.Commands {
		if strings.TrimSpace(command) != "" {
			return true
		}
	}
	return false
}

// gateMode returns the effective mode of a gate. A gate that only names
// commands is a command gate.
func gateMode(gate VerificationGate) string {
	mode := strings.ToLower(strings.TrimSpace(gate.Mode))
	if mode == "" && commandHasContent(gate) {
		return "command"
	}
	return mode
}

// CommandNeedsRepository reports whether a gate command inspects or mutates a
// git checkout and therefore belongs in the repositories scope.
func CommandNeedsRepository(command string) bool {
	cmd := strings.TrimSpace(command)
	if rest, ok := strings.CutPrefix(cmd, "set -e"); ok {
		cmd = strings.TrimSpace(rest)
	}
	if cmd == "" {
		return false
	}
	return strings.Contains(cmd, "git ") ||
		strings.Contains(cmd, "git\t") ||
		strings.Contains(cmd, ".git/") ||
		strings.Contains(cmd, "$(git")
}

// ValidateVerificationGate requires a command gate to declare its scope.
// Manual gates and gates without commands may omit the field.
func ValidateVerificationGate(gate VerificationGate) error {
	mode := gateMode(gate)
	switch mode {
	case "", "command", "manual":
	default:
		return fmt.Errorf("verification gate %s has invalid mode %q", gate.ID, gate.Mode)
	}
	scope := strings.TrimSpace(gate.ExecutionScope)
	if scope != "" && scope != VerificationScopeWorkspace && scope != VerificationScopeRepositories {
		return fmt.Errorf("verification gate %s has invalid executionScope %q", gate.ID, gate.ExecutionScope)
	}
	if mode == "manual" || !commandHasContent(gate) {
		return nil
	}
	if scope != "" {
		return nil
	}
	id := strings.TrimSpace(gate.ID)
	if id == "" {
		id = strings.TrimSpace(gate.Name)
	}
	if id == "" {
		id = "unnamed"
	}
	return fmt.Errorf("verification gate %s requires executionScope %q or %q",
		id, VerificationScopeWorkspace, VerificationScopeRepositories)
}

// ValidateVerificationGates validates every gate of a set.
func ValidateVerificationGates(gates []VerificationGate) error {
	for _, gate := range gates {
		if err := ValidateVerificationGate(gate); err != nil {
			return err
		}
	}
	return nil
}

// SplitVerificationGates separates legacy gates without a scope into a
// workspace-scoped gate and a repositories-scoped git gate. Gates that already
// declare a scope are left unchanged.
func SplitVerificationGates(gates []VerificationGate) []VerificationGate {
	used := make(map[string]bool, len(gates)*2)
	for _, gate := range gates {
		if id := strings.TrimSpace(gate.ID); id != "" {
			used[id] = true
		}
	}
	out := make([]VerificationGate, 0, len(gates)+2)
	for _, gate := range gates {
		if strings.TrimSpace(gate.ExecutionScope) != "" {
			out = append(out, gate)
			continue
		}
		workspaceCmds, repoCmds := partitionGateCommands(gate.Commands)
		switch {
		case len(workspaceCmds) == 0 && len(repoCmds) == 0:
			out = append(out, gate)
		case len(repoCmds) == 0:
			gate.Commands = workspaceCmds
			gate.ExecutionScope = VerificationScopeWorkspace
			out = append(out, gate)
		case len(workspaceCmds) == 0:
			gate.Commands = repoCmds
			gate.ExecutionScope = VerificationScopeRepositories
			out = append(out, gate)
		default:
			workspaceGate := gate
			workspaceGate.Commands = workspaceCmds
			workspaceGate.ExecutionScope = VerificationScopeWorkspace
			out = append(out, workspaceGate, repositoryGitGate(gate, repoCmds, used))
		}
	}
	return out
}

// partitionGateCommands drops blank commands and splits the rest into
// workspace-scoped checks and repositories-scoped git checks.
func partitionGateCommands(commands []string) (workspaceCmds, repoCmds []string) {
	for _, command := range commands {
		if strings.TrimSpace(command) == "" {
			continue
		}
		if CommandNeedsRepository(command) {
			repoCmds = append(repoCmds, command)
			continue
		}
		workspaceCmds = append(workspaceCmds, command)
	}
	return workspaceCmds, repoCmds
}

// uniqueGateID returns an id that is not taken yet.
func uniqueGateID(base string, used map[string]bool) string {
	id := strings.TrimSpace(base)
	if id == "" {
		id = "gate-git"
	}
	if !used[id] {
		return id
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", id, i)
		if !used[candidate] {
			return candidate
		}
	}
}

// repositoryGitGate derives the repositories-scoped companion of a gate that
// runs repoCmds, reserving its unique "-git" id in used.
func repositoryGitGate(gate VerificationGate, repoCmds []string, used map[string]bool) VerificationGate {
	repoGate := gate
	baseID := strings.TrimSpace(gate.ID)
	if baseID == "" {
		baseID = "gate"
	}
	repoGate.ID = uniqueGateID(baseID+"-git", used)
	used[repoGate.ID] = true
	if name := strings.TrimSpace(gate.Name); name != "" {
		repoGate.Name = name + " · Git 检查"
	} else {
		repoGate.Name = "Git 检查"
	}
	repoGate.Commands = repoCmds
	repoGate.ExecutionScope = VerificationScopeRepositories
	return repoGate
}
