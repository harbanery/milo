package chat

import (
	"testing"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DROID.md fix-list terbaru ("untuk menjawab salah satu quick chat di chat,
// maka ambil dulu dari field message. jika tidak ada baru dari generate
// answer dan pastikan berkaitan (!IMPORTANT)"): a matched quick chat is
// answered instantly from its stored message field — the chip pick sends
// the quick chat's TITLE and the typed command sends "/shortcut", both
// take the template. Only a quick chat without a message template (no
// match, or a blank field) falls through to the generate-answer path, and
// an empty template must never ship an empty bubble.
func TestQuickChatTemplateReply(t *testing.T) {
	if quickChatTemplateReply(nil) {
		t.Fatalf("no quick chat match = generate answer path, not an instant template")
	}
	if quickChatTemplateReply(&entity.QuickChat{Title: "Cuti tahunan berapa hari?", Message: "   "}) {
		t.Fatalf("blank message field = generate answer path (fix-list: template hanya dipakai bila field message ADA isinya)")
	}
	if !quickChatTemplateReply(&entity.QuickChat{Title: "Cuti tahunan berapa hari?", Message: "Paling sedikit 12 hari kerja.\n\nSetelah 12 bulan bekerja terus-menerus."}) {
		t.Fatalf("stored message field = instant template reply")
	}
}
