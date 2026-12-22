package ingest

import (
	"encoding/json"
	"testing"
)

// DROID.md fix-list: "discarding malformed job {\"document_id\":18,...}:
// json: cannot unmarshal number into Go struct field Job.document_id of type
// string". The fullstack milo-portal serialized the id as a JSON number (its
// pg bigint parser returns a JS number), so the worker threw every job away.
// UnmarshalJSON must accept BOTH spellings and normalize to the decimal
// string the pipeline parses with strconv.ParseInt.
func TestJobUnmarshalAcceptsStringAndNumberIDs(t *testing.T) {
	cases := []struct {
		name       string
		payload    string
		wantDocID  string
		wantFaqID  string
		wantAction string
	}{
		{
			name:       "document_id string (canonical contract)",
			payload:    `{"document_id":"18","action":"ingest"}`,
			wantDocID:  "18",
			wantAction: "ingest",
		},
		{
			name:       "document_id number (milo-portal bug payload)",
			payload:    `{"document_id":18,"action":"ingest"}`,
			wantDocID:  "18",
			wantAction: "ingest",
		},
		{
			name:       "faq_id number",
			payload:    `{"faq_id":13,"action":"faq_embed"}`,
			wantFaqID:  "13",
			wantAction: "faq_embed",
		},
		{
			name:       "faq_id string",
			payload:    `{"faq_id":"13","action":"faq_embed"}`,
			wantFaqID:  "13",
			wantAction: "faq_embed",
		},
		{
			name:       "large bigint id keeps full precision",
			payload:    `{"document_id":9007199254740993,"action":"reindex"}`,
			wantDocID:  "9007199254740993",
			wantAction: "reindex",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var job Job
			if err := json.Unmarshal([]byte(tc.payload), &job); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.payload, err)
			}
			if job.DocumentID != tc.wantDocID {
				t.Errorf("DocumentID = %q, ingin %q", job.DocumentID, tc.wantDocID)
			}
			if job.FaqID != tc.wantFaqID {
				t.Errorf("FaqID = %q, ingin %q", job.FaqID, tc.wantFaqID)
			}
			if job.Action != tc.wantAction {
				t.Errorf("Action = %q, ingin %q", job.Action, tc.wantAction)
			}
		})
	}
}

// A payload with neither id must decode to empty ids so loop.go can discard
// it with its own explicit "without document_id/faq_id" message, not a
// spurious unmarshal error.
func TestJobUnmarshalEmptyIDs(t *testing.T) {
	var job Job
	if err := json.Unmarshal([]byte(`{"action":"ingest"}`), &job); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if job.DocumentID != "" || job.FaqID != "" {
		t.Errorf("ids harus kosong, dapat doc=%q faq=%q", job.DocumentID, job.FaqID)
	}
}
