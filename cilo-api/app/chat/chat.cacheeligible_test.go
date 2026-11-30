package chat

import "testing"

// DROID.md fix-list terbaru (!IMPORTANT sitasi antar conversation: "untuk
// sitasinya ada yang masih kesimpan dari chat sebelumnya dan beda
// conversation, contohnya ada dokumen a dan b sebelumnya sempet minta
// dokumen dapatnya dokumen a namun saat buat conversation baru & topic
// yang berbeda dan meminta dokumen masih mengirimkan dokumen a padahal
// harusnya dokumen b, tolong disesuaikan cache/redis-nya"): giliran
// permintaan berkas tidak boleh membaca cache jawaban global, tidak boleh
// memakai replay proven, dan tidak boleh menuliskan jawabannya kembali ke
// cache — semua itu lintas conversation, sedangkan dokumen yang dikirim
// harus datang dari conversation ini (replay riwayat) atau retrieval segar.
func TestAnswerCacheEligibleFileRequestsExcluded(t *testing.T) {
	// Phrases that used to hit the OLD conversation's proven row / cache
	// entry verbatim and leak its documents into the new conversation.
	fileRequests := []string{
		"kirim dokumennya",
		"kirim file-nya",
		"Kirim dokumennya dong",
		"lampirkan pdf-nya",
		"boleh kirim dokumen aslinya?",
		"tunjukkan dokumennya",
		"mau softcopy-nya",
		"bagikan berkasnya",
		"berapa jatah cuti tahunan? kirim juga filenya",
	}
	for _, message := range fileRequests {
		if answerCacheEligible(message) {
			t.Errorf("answerCacheEligible(%q) = true, want false (file request is conversation-scoped)", message)
		}
	}
}

func TestAnswerCacheEligibleNormalTurnsIncluded(t *testing.T) {
	normal := []string{
		"berapa jatah cuti tahunan saya?",
		"kalau sakit selama 3 sampai 4 hari kerja apa saja syarat izin yang diperlukan",
		"bagaimana dengan cuti melahirkan",
		"test",
		"halo",
		"",
	}
	for _, message := range normal {
		if !answerCacheEligible(message) {
			t.Errorf("answerCacheEligible(%q) = false, want true (normal turn may use the cache)", message)
		}
	}
}

// The leak scenario end to end at the unit level: the exact phrase that
// FindProvenAnswer would have matched across conversations ("kirim
// dokumennya" in the new conversation == the old conversation's USER
// message) is now rejected before the proven lookup ever runs, and the
// delivered answer therefore comes from this conversation's own history
// or a fresh retrieval instead of the old conversation's documents.
func TestAnswerCacheEligibleBlocksCrossConversationLeakPhrases(t *testing.T) {
	scenario := []struct {
		conversation  string
		topic         string
		message       string
		wantDelivered string
	}{
		{"conversation lama", "topik A (dokumen a)", "kirim dokumennya", "dokumen a"},
		{"conversation baru", "topik B (dokumen b)", "kirim dokumennya", "dokumen b"},
	}
	for _, turn := range scenario {
		if answerCacheEligible(turn.message) {
			t.Fatalf("[%s] %q masih memakai cache/proven lintas conversation — dokumen %s akan bocor ke giliran ini",
				turn.conversation, turn.message, turn.wantDelivered)
		}
	}
}
