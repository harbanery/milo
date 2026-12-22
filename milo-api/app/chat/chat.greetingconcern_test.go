package chat

import (
	"strings"
	"testing"
)

// docs/my_concern_greetings.md Opsi A (gate identitas + jawaban
// deterministik): pertanyaan identitas bot adalah pertanyaan branding —
// bukan pertanyaan pengetahuan — dan harus terdeteksi supaya dijawab
// replyIdentity (0 panggilan Gemini), bukan jatuh ke RAG lalu fallback
// "data tidak tersedia". Probe §7 dokumen: "kamu siapa?", "kamu milo atau
// civa?".
func TestIsBotIdentityQuestion(t *testing.T) {
	identities := []string{
		"kamu siapa?", "Kamu siapa", "siapa kamu", "siapakah kamu?",
		"kamu milo atau civa?", "milo atau civa", "kamu milo", "kamu civa",
		"apa itu milo", "apa itu civa", "siapa milo", "apakah kamu bot",
		"kamu bot apa", "kamu robot apa", "kamu manusia atau bot",
		"apa nama kamu", "siapa nama kamu", "namamu siapa", "nama kamu siapa",
		"perkenalkan dirimu", "kenalkan diri kamu",
		"siapa yang menjawab", "ngobrol sama siapa",
		"who are you", "are you a bot", "whats your name",
	}
	for _, message := range identities {
		if !isBotIdentityQuestion(message) {
			t.Errorf("isBotIdentityQuestion(%q) = false; want true (pertanyaan identitas)", message)
		}
	}

	// Pertanyaan pengetahuan (termasuk yang memuat kata "siapa"/"apa")
	// tetap ke jalur RAG — gate identitas hanya untuk pertanyaan tentang
	// BOT-nya sendiri.
	questions := []string{
		"berapa hari cuti tahunan",
		"siapa direktur human capital",
		"apa itu cuti tahunan",
		"apa itu lembur dan bagaimana cara mengajukannya",
		"siapa yang mengurus klaim kesehatan karyawan",
		"selamat pagi",
		"terima kasih",
		"test",
		"", "!!!",
	}
	for _, message := range questions {
		if isBotIdentityQuestion(message) {
			t.Errorf("isBotIdentityQuestion(%q) = true; want false (pertanyaan biasa bukan identitas)", message)
		}
	}
}

// docs/my_concern_greetings.md Opsi B (perluas gate basa-basi): small talk
// murni — kabar, terima kasih, acknowledgment, fragmen pembatalan —
// dijawab konversasional di giliran mana pun TANPA syarat sitasi, sedangkan
// frasa lanjutan kontekstual ("ada lagi", "itu saja", "topik lain") tetap
// memakai jalur isConversationalFollowUp yang mensyaratkan sitasi (§6:
// jangan lepas syarat sitasi untuk frasa yang merujuk jawaban RAG).
func TestIsPureSmallTalk(t *testing.T) {
	smallTalk := []string{
		// kabar (probe §7: "bagaimana kabarmu?")
		"apa kabar", "Apa kabar?", "bagaimana kabarmu?", "gimana kabarnya",
		"kabarmu", "kabarnya", "kabar kamu", "apa kabar ya kak",
		// terima kasih
		"terima kasih", "Terima kasih!", "makasih ya kak", "makasih banyak",
		"thanks", "thx", "trims", "thank you",
		// acknowledgment
		"oke", "oke deh", "sip", "siap", "noted", "paham", "benar", "mantap",
		// fragmen pembatalan (probe §7: "belum ada")
		"belum ada", "Belum ada.", "sudah tidak ada", "nggak jadi",
		"tidak jadi", "gak jadi dong", "batal", "cancel", "gpp",
	}
	for _, message := range smallTalk {
		if !isPureSmallTalk(message) {
			t.Errorf("isPureSmallTalk(%q) = false; want true (small talk murni tanpa syarat sitasi)", message)
		}
	}

	// Frasa lanjutan kontekstual + pertanyaan pengetahuan + domain pendek
	// TIDAK boleh small talk murni.
	notSmallTalk := []string{
		// kontekstual — butuh sitasi jawaban RAG sebelumnya
		"ada lagi", "apa lagi", "itu saja", "cukup sekian", "topik lain",
		"selain itu", "masih ada", "informasi lain",
		// pertanyaan pengetahuan
		"berapa hari cuti tahunan", "bagaimana cara mengajukan izin sakit",
		"apa kabar cuti saya",
		// domain pendek — tetap retrieval (behaviour FAQ: "cuti"/"gaji")
		"cuti", "gaji", "cuti tahunan", "absensi kantor",
		// identitas & sapaan punya jalurnya sendiri
		"kamu siapa", "selamat pagi saya mau tanya cuti",
	}
	for _, message := range notSmallTalk {
		if isPureSmallTalk(message) {
			t.Errorf("isPureSmallTalk(%q) = true; want false (bukan small talk murni)", message)
		}
	}
}

// docs/my_concern_greetings.md Opsi C (guard fragmen pendek): pesan yang
// SELURUH katanya kata kosong — termasuk probe §7 "belum ada" yang
// sebelumnya di-echo fallback sebagai "belum ada civa" — diarahkan ke
// jalur conversational, bukan RAG. Kata domain tidak pernah dianggap kata
// kosong.
func TestIsShortNonKnowledgeFragment(t *testing.T) {
	fragments := []string{
		"belum ada civa", "udah dong", "gitu aja", "iya sudah", "nggak",
		"belum ada deh", "iya kamu", "bot ya", "milo ya",
	}
	for _, message := range fragments {
		if !isShortNonKnowledgeFragment(message) {
			t.Errorf("isShortNonKnowledgeFragment(%q) = false; want true (fragmen non-pengetahuan)", message)
		}
	}

	notFragments := []string{
		"cuti", "gaji", "cuti tahunan", // domain — tetap RAG
		"apa kabar",                // small talk murni (Opsi B)
		"kamu siapa",               // identitas (Opsi A)
		"berapa hari cuti tahunan", // pertanyaan pengetahuan
		"sisa cuti saya",           // "sisa" bukan kata kosong
		"asdfghjkl",                // mash — jalur check probe
		"", "?!?",
	}
	for _, message := range notFragments {
		if isShortNonKnowledgeFragment(message) {
			t.Errorf("isShortNonKnowledgeFragment(%q) = true; want false (bukan fragmen kosong)", message)
		}
	}
}

// docs/my_concern_greetings.md Opsi D (dua jenis fallback): pesan
// non-pengetahuan yang gagal retrieval memakai maaf generik TANPA
// meng-echo isi pesan sebagai "topik data"; echo topik hanya untuk pesan
// ber-kata-tanya substantif.
func TestIsNonKnowledgeMessage(t *testing.T) {
	nonKnowledge := []string{
		"belum ada civa", "apa kabar", "kabarmu", "kamu siapa",
		"kamu milo atau civa", "oke deh", "udah dong", "gpp",
		"gaji saya", // fragmen pendek tanpa kata tanya
		"",          // gambar tanpa caption
	}
	for _, message := range nonKnowledge {
		if !isNonKnowledgeMessage(message) {
			t.Errorf("isNonKnowledgeMessage(%q) = false; want true (fallback generik, bukan echo topik)", message)
		}
	}

	knowledge := []string{
		"berapa hari cuti tahunan",
		"bagaimana cara mengajukan izin sakit",
		"jam kerja kantor jam berapa",
		"saya mau tanya tentang program mentoring",
		"tolong kirim dokumennya",
	}
	for _, message := range knowledge {
		if isNonKnowledgeMessage(message) {
			t.Errorf("isNonKnowledgeMessage(%q) = true; want false (pertanyaan pengetahuan tetap di-echo topiknya)", message)
		}
	}
}

// docs/my_concern_greetings.md Opsi E (klasifikasi intent via LLM):
// klasifikasi hanya untuk pesan pendek ambigu — tanpa kata tanya, bukan
// intent dokumen/berkas, dan belum tertangkap gate deterministik.
func TestIntentClassifyEligible(t *testing.T) {
	eligible := []string{
		"gaji saya", "absensi kantor", "lembur gaji",
	}
	for _, message := range eligible {
		if !intentClassifyEligible(message) {
			t.Errorf("intentClassifyEligible(%q) = false; want true (fragmen ambigu layak diklasifikasi)", message)
		}
	}

	notEligible := []string{
		"berapa jatah cuti",                    // kata tanya → jelas pengetahuan
		"bagaimana cara mengajukan cuti",       // kata tanya
		"kirim dokumen cuti",                   // intent berkas + kata kerja
		"apakah ada dokumen tentang cuti",      // intent keberadaan dokumen
		"cara pengajuan cuti tahunan karyawan", // > 4 kata
		"belum ada",                            // tertangkap Opsi B lebih dulu
		"", "??",
	}
	for _, message := range notEligible {
		if intentClassifyEligible(message) {
			t.Errorf("intentClassifyEligible(%q) = true; want false (tidak perlu klasifikasi LLM)", message)
		}
	}
}

// docs/my_concern_greetings.md §7 (metrik verifikasi): setiap probe
// basa-basi/identitas/fragmen HARUS tertangkap fast path deterministik —
// tidak ada yang lolos ke embedding (log "EMBED QUERY" tidak boleh
// muncul untuk probe ini).
func TestConcernGreetingProbesNeverReachRAG(t *testing.T) {
	probes := []string{
		"kamu siapa?", "kamu milo atau civa?", "bagaimana kabarmu?",
		"belum ada", "belum ada civa", "apa kabar?", "kabarmu",
		"nggak jadi", "terima kasih", "oke deh", "udah dong",
	}
	for _, message := range probes {
		caught := isGreeting(message) || isCheckProbe(message) ||
			isBotIdentityQuestion(message) || isPureSmallTalk(message) ||
			isShortNonKnowledgeFragment(message)
		if !caught {
			t.Errorf("probe %q lolos fast path — akan jatuh ke RAG/fallback; harus tertangkap gate deterministik", message)
		}
	}

	// Pertanyaan pengetahuan nyata tetap memakai jalur RAG (embedding,
	// pencarian vektor, LLM-1) — fast path tidak boleh mencurinya.
	questions := []string{
		"berapa hari cuti tahunan saya",
		"bagaimana cara mengajukan izin sakit?",
		"apakah ada dokumen tentang cuti?",
		"kirim dokumennya dong",
		"selamat pagi, saya mau tanya cuti tahunan",
		"jam berapa malam ini kantor tutup",
		"cuti", "gaji",
	}
	for _, message := range questions {
		caught := isGreeting(message) || isCheckProbe(message) ||
			isBotIdentityQuestion(message) || isPureSmallTalk(message) ||
			isShortNonKnowledgeFragment(message)
		if caught {
			t.Errorf("pertanyaan %q tertangkap fast path — harus tetap ke jalur RAG", message)
		}
	}
}

// docs/my_concern_greetings.md Opsi D: maaf non-pengetahuan tidak pernah
// memuat placeholder echo (%q) dan tidak mem-framing basa-basi sebagai
// "data tidak tersedia"; format echo tetap memuat %q untuk topik.
func TestFallbackApologyCopies(t *testing.T) {
	if strings.Contains(fallbackMisunderstandingApology, "%") {
		t.Errorf("fallbackMisunderstandingApology tidak boleh memuat placeholder echo, got %q", fallbackMisunderstandingApology)
	}
	for _, want := range []string{"belum menangkap maksud", "lebih spesifik"} {
		if !strings.Contains(fallbackMisunderstandingApology, want) {
			t.Errorf("fallbackMisunderstandingApology harus memuat %q, got %q", want, fallbackMisunderstandingApology)
		}
	}
	for _, banned := range []string{"belum tersedia", "basis data"} {
		if strings.Contains(fallbackMisunderstandingApology, banned) {
			t.Errorf("fallbackMisunderstandingApology tidak boleh mem-framing %q (itu milik jalur data)", banned)
		}
	}
	if !strings.Contains(fallbackApologyFormat, "%q") {
		t.Errorf("fallbackApologyFormat harus memuat %q untuk echo topik pengetahuan", "%q")
	}
}

// docs/my_concern_greetings.md Opsi B/C/E: instruksi conversational harus
// mengajari LLM bentuk pesan yang kini masuk jalurnya — kabar, fragmen
// acknowledgment — supaya dibalas konfirmasi singkat, bukan klarifikasi.
func TestConversationalInstructionCoversSmallTalkShapes(t *testing.T) {
	for _, want := range []string{
		"menanyakan kabar",
		"\"belum ada\"",
		"\"nggak jadi\"",
		"konfirmasi singkat",
		"jangan bertanya klarifikasi",
	} {
		if !strings.Contains(conversationalSystemInstruction, want) {
			t.Errorf("conversationalSystemInstruction missing %q", want)
		}
	}
}
