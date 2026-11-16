package chat

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DROID.md fix-list ("keyword {quick_chats} tidak bisa di-translate di
// mobile" + "tidak hanya quick_chats tapi juga quick_chat_groups"): the
// rendered hint must never contain either literal placeholder — the bubble
// text carries this exact string, so a leak means mobile users see the
// keyword verbatim.
func TestRenderQuickChatHintNeverLeaksPlaceholder(t *testing.T) {
	chats := []entity.QuickChat{
		{Title: "Ringkasan Time Management"},
		{Title: "Matriks Eisenhower"},
	}
	groups := []QuickChatGroup{
		{ID: uuid.New(), Name: "Time Management", QuickChats: chats},
		{ID: uuid.New(), Name: "CTOD"},
	}

	hint := renderQuickChatHint(fallbackQuickChatHint, chats, groups)
	if strings.Contains(hint, "{quick_chats}") || strings.Contains(hint, "{quick_chat_groups}") {
		t.Fatalf("rendered hint still carries a placeholder: %q", hint)
	}
	for _, label := range []string{"Ringkasan Time Management", "Matriks Eisenhower"} {
		if !strings.Contains(hint, label) {
			t.Fatalf("rendered hint must embed the label %q, got %q", label, hint)
		}
	}

	// The group template renders the CATEGORY names, not the chat labels.
	groupHint := renderQuickChatHint("Coba pilih topik {quick_chat_groups} ya!", chats, groups)
	if groupHint != "Coba pilih topik Time Management, CTOD ya!" {
		t.Fatalf("group keyword must render the category names, got %q", groupHint)
	}

	empty := renderQuickChatHint(fallbackQuickChatHint, nil, nil)
	if strings.Contains(empty, "{quick_chats}") || strings.Contains(empty, "{quick_chat_groups}") {
		t.Fatalf("empty-chat hint still carries a placeholder: %q", empty)
	}
	if !strings.Contains(empty, "Quick Chat") {
		t.Fatalf("empty-chat hint must fall back to the words \"Quick Chat\", got %q", empty)
	}

	emptyGroups := renderQuickChatHint("Pilih {quick_chat_groups}!", chats, nil)
	if emptyGroups != "Pilih Quick Chat!" {
		t.Fatalf("empty-group hint must fall back to the words \"Quick Chat\", got %q", emptyGroups)
	}
}
