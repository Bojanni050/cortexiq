package capture

import "regexp"

// MemoryTagOpen and MemoryTagClose mark the block a session receives from
// BuildInjection. Capture strips the block again, so a stored turn never
// contains memory the session was given and memory cannot recapture itself.
const (
	MemoryTagOpen  = "<cortexiq-memory>"
	MemoryTagClose = "</cortexiq-memory>"
)

// memoryTagRE also matches an unclosed block: a transcript may be truncated
// mid-injection, and the rest of that text is still injected memory.
var memoryTagRE = regexp.MustCompile(`(?s)<cortexiq-memory>.*?(?:</cortexiq-memory>|$)`)

// StripInjectedMemory removes marked injection blocks from text. Text without
// markers is returned unchanged.
func StripInjectedMemory(s string) string {
	return memoryTagRE.ReplaceAllString(s, "")
}
