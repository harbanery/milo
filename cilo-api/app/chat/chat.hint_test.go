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
//
// The hint template takes {quick_chat_groups} (fix-list: "data yang diambil
// quick chat category/group bukan quick chat") — it renders the CATEGORY
// names, not the quick-chat titles.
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
	if !strings.Contains(hint, "Time Management, CTOD") {
		t.Fatalf("hint must render the CATEGORY names, got %q", hint)
	}
	if strings.Contains(hint, "Ringkasan Time Management") {
		t.Fatalf("hint must not list quick-chat titles, got %q", hint)
	}
	if !strings.HasPrefix(hint, quickChatHintPrefix) {
		t.Fatalf("hint must keep the stable lead-in %q, got %q", quickChatHintPrefix, hint)
	}

	// The chat-title keyword still renders for templates that use it.
	chatHint := renderQuickChatHint("Coba tanyakan {quick_chats} ya!", chats, groups)
	if chatHint != "Coba tanyakan Ringkasan Time Management, Matriks Eisenhower ya!" {
		t.Fatalf("chat keyword must render the chat titles, got %q", chatHint)
	}

	empty := renderQuickChatHint(fallbackQuickChatHint, nil, nil)
	if strings.Contains(empty, "{quick_chats}") || strings.Contains(empty, "{quick_chat_groups}") {
		t.Fatalf("empty hint still carries a placeholder: %q", empty)
	}
	if !strings.Contains(empty, "Quick Chat") {
		t.Fatalf("empty hint must fall back to the words \"Quick Chat\", got %q", empty)
	}
}
