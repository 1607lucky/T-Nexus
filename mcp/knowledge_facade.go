package mcp

import "TNexus/mcp/knowledge"

type (
	Knowledge         = knowledge.Knowledge
	SkillHit          = knowledge.SkillHit
	SkillImportResult = knowledge.SkillImportResult
)

func newKnowledge() *Knowledge { return knowledge.New() }

func skillNameOK(name string) bool { return knowledge.SkillNameOK(name) }

func normalizeImportedSkill(nameHint, body string) (string, string, error) {
	return knowledge.NormalizeImportedSkill(nameHint, body)
}
