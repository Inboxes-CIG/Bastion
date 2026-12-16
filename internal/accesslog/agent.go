package accesslog

import "github.com/inboxes-cig/bastion/internal/bot"

// AnnotateEntries fills the computed agent classification fields used by the
// Logs API so the UI and Top Stats share the same bot/browser detection.
func AnnotateEntries(entries []Entry) {
	if len(entries) == 0 {
		return
	}
	cache := make(map[string]bot.AgentInfo, 16)
	for i := range entries {
		info := cachedAgentInfo(entries[i].UserAgent, cache)
		entries[i].AgentLabel = info.Label
		entries[i].AgentCategory = info.Category
		entries[i].AgentBot = info.IsBot
	}
}
