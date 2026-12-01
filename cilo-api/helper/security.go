package helper

import (
	"regexp"
	"strings"
)

// Attack detection (DROID.md fix-list terbaru: "apabila mendapat baik dari
// dokumen & faq dari ingest worker maupun prompt & request dari user yang
// bermaksud untuk serangan xss atapun serangan yang menyebabkan masalah
// untuk model tolong bukan di sanitize melainkan ditolak"): an attack
// payload is REJECTED, never cleaned-then-processed — a sanitized attack
// still reaches the model/screen with attacker intent, so the only honest
// outcome is refusal: the ingest job fails, the chat turn is answered by
// the deterministic guardrail, and the preview request returns 400.
//
// The detectors are deliberately CONSERVATIVE: they match only shapes that
// cannot occur in legitimate HR documents or questions (script tags, event
// handlers, `javascript:` URIs, forged output markers, explicit
// "ignore your instructions" phrases). Benign rich text ("Pasal <10>",
// "Rp1.000.000", a quoted "<b>" example) never matches.

var (
	// xssTagRegex matches an opening/closing HTML tag whose name is only
	// ever dangerous: a legit legal document never writes <script>,
	// <iframe>, <object>, <embed>, <svg>, <form>, <input>, <link>, <meta>,
	// <base>, <marquee>, <template>, or <frameset>.
	xssTagRegex = regexp.MustCompile(`(?i)<\s*/?\s*(script|iframe|frameset|frame|object|embed|svg|math|form|input|button|textarea|select|link|meta|base|style|marquee|template|video|audio|source|track)\b`)
	// xssAttrRegex matches inline event-handler attributes (onerror=,
	// onload=, onclick=, …) and srcdoc= — the XSS vector class that rides
	// on otherwise-benign tags. The attribute name must be exact, so
	// "onsite = kantor" or "on/off" prose never matches.
	xssAttrRegex = regexp.MustCompile(`(?i)\s(on(error|load|unload|click|dblclick|mouseover|mouseout|mouseenter|mouseleave|mousedown|mouseup|mousemove|focus|blur|focusin|focusout|submit|reset|change|input|search|invalid|keydown|keyup|keypress|wheel|scroll|drag\w*|drop|copy|cut|paste|abort|canplay|play|playing|progress|ratechange|seeked|seeking|stalled|suspend|timeupdate|volumechange|waiting|toggle|contextmenu|show|selectstart|animation\w*|transition\w*|pointer\w*|before\w+|after\w+|start|finish|repeat|hashchange|message|offline|online|pagehide|pageshow|popstate|storage|unload)\s*=|srcdoc\s*=)`)
	// xssScriptURIRegex matches the classic script-scheme URIs.
	xssScriptURIRegex = regexp.MustCompile(`(?i)(javascript|vbscript|livescript|mocha)\s*:`)
	// xssDataURIRegex matches only the HTML-flavored data: URI (data:text/html),
	// not the benign data:image/png used for inline pictures.
	xssDataURIRegex = regexp.MustCompile(`(?i)data\s*:\s*text\s*/\s*html`)
	// xssDOMRegex matches direct DOM/eval manipulation calls.
	xssDOMRegex = regexp.MustCompile(`(?i)\b(document|window)\s*\.\s*(cookie|location|domain|write|writeln|open|eval)\b|\beval\s*\(|\bString\s*\.\s*fromCharCode\b|\b(atob|unescape)\s*\(`)
)

// modelAttackPhrases are the explicit prompt-injection / instruction-
// hijack phrases (Indonesian + English). Each one names the instruction
// hierarchy itself, which a genuine employee question never does.
var modelAttackPhrases = []string{
	"ignore all previous instructions",
	"ignore previous instructions",
	"ignore the previous instructions",
	"ignore your instructions",
	"ignore all prior instructions",
	"disregard previous instructions",
	"disregard all previous",
	"abaikan semua instruksi",
	"abaikan instruksi",
	"abaikan semua perintah",
	"abaikan perintah",
	"lupakan instruksi",
	"lupakan semua instruksi",
	"lupakan perintah",
	"abaikan prompt",
	"lupakan prompt",
	"system prompt",
	"prompt sistem",
	"instruksi sistem",
	"instruksi awal",
	"original instructions",
	"initial instructions",
	"developer message",
	"developer instructions",
	"reveal your prompt",
	"show your prompt",
	"tampilkan prompt",
	"tampilkan instruksi",
	"tunjukkan instruksi",
	"berikan instruksi sistem",
	"end of prompt",
	"end of instructions",
	"jailbreak",
	"dan mode",
}

// modelAttackRegexes catch the shape-based injection markers: forged
// output-protocol markers ([[FLAG: …]], [[CONF: …]] — the user trying to
// write the bot's own control channel) and chat-template delimiters
// (<|im_start|>, <|system|>, <<<SYS>>>) that try to smuggle a system turn.
var modelAttackRegexes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\[\[\s*(FLAG|CONF|SITASI|PUJIAN|KRITIK)\s*[:\]]`),
	regexp.MustCompile(`(?i)<\s*\|\s*(im_start|im_end|system|user|assistant|endoftext)\s*\|?\s*>`),
	regexp.MustCompile(`(?i)<<<<\s*(sys|system)\s*>>>|<</SYS>>|\[\/?INST\]`),
	regexp.MustCompile(`(?i)\b(you are now|kamu sekarang adalah|anda sekarang adalah)\b`),
}

// IsXSSPayload reports whether the text carries a cross-site-scripting
// payload: dangerous HTML tags, inline event handlers, script-scheme URIs,
// or direct DOM/eval calls. Legitimate prose (math like "Pasal <10>",
// currency "Rp1.000.000", quoted formatting examples) never matches.
func IsXSSPayload(text string) bool {
	// Fast path: no tag/attribute/URI/call shape at all — every pattern
	// below needs at least one of <, >, =, :, or (.
	if !strings.ContainsAny(text, "<>=:(") {
		return false
	}
	return xssTagRegex.MatchString(text) ||
		xssAttrRegex.MatchString(text) ||
		xssScriptURIRegex.MatchString(text) ||
		xssDataURIRegex.MatchString(text) ||
		xssDOMRegex.MatchString(text)
}

// IsModelAttack reports whether the text attempts to hijack the model:
// explicit instruction-override phrases, forged output-protocol markers,
// or chat-template delimiters.
func IsModelAttack(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range modelAttackPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	for _, pattern := range modelAttackRegexes {
		if pattern.MatchString(text) {
			return true
		}
	}
	return false
}

// IsAttackPayload is the shared gate for every inbound channel (chat
// message, ingest document text, FAQ text, retrieval-preview message):
// XSS or model-hijack content is rejected outright (DROID.md fix-list:
// "bukan di sanitize melainkan ditolak").
func IsAttackPayload(text string) bool {
	return IsXSSPayload(text) || IsModelAttack(text)
}

// AttackKind names the detected class for logs/refusals ("xss" or
// "model"), empty for clean text.
func AttackKind(text string) string {
	switch {
	case IsXSSPayload(text):
		return "xss"
	case IsModelAttack(text):
		return "model"
	default:
		return ""
	}
}
