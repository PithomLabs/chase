package host

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

type fakeSent struct {
	id       string
	threadID string
}

type fakeCapturedSend struct {
	messageIDHeader string
	threadIDReq     string
	raw             string
}

type fakeGmailAPI struct {
	mu        sync.Mutex
	byHeader  map[string]fakeSent
	captured  []fakeCapturedSend
	sendCount int
}

func (f *fakeGmailAPI) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"test-access","expires_in":3600}`))
	})
	mux.HandleFunc("POST /gmail/v1/users/me/messages/send", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var wire struct {
			Raw      string `json:"raw"`
			ThreadID string `json:"threadId"`
		}
		_ = json.Unmarshal(body, &wire)
		raw, _ := base64.RawURLEncoding.DecodeString(wire.Raw)
		msgID := ""
		for _, line := range strings.Split(string(raw), "\r\n") {
			if strings.HasPrefix(line, "Message-ID: <") {
				msgID = strings.TrimSuffix(strings.TrimPrefix(line, "Message-ID: <"), ">")
			}
		}
		f.mu.Lock()
		threadID := wire.ThreadID
		if threadID == "" {
			threadID = "th-" + msgID
		}
		rec := fakeSent{id: "gm-" + msgID, threadID: threadID}
		f.byHeader[msgID] = rec
		f.captured = append(f.captured, fakeCapturedSend{messageIDHeader: msgID, threadIDReq: wire.ThreadID, raw: string(raw)})
		f.sendCount++
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": rec.id, "threadId": rec.threadID})
	})
	mux.HandleFunc("GET /gmail/v1/users/me/messages", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		want := strings.TrimPrefix(q, "rfc822msgid:")
		f.mu.Lock()
		rec, ok := f.byHeader[want]
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			_, _ = w.Write([]byte(`{"messages":[]}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"messages": []map[string]string{{"id": rec.id, "threadId": rec.threadID}}})
	})
	mux.HandleFunc("GET /gmail/v1/users/me/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		var found *fakeSent
		for _, rec := range f.byHeader {
			recCopy := rec
			if rec.id == r.PathValue("id") {
				found = &recCopy
			}
		}
		f.mu.Unlock()
		if found == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": found.id, "threadId": found.threadID})
	})
	return mux
}

func (f *fakeGmailAPI) sends() []fakeCapturedSend {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeCapturedSend(nil), f.captured...)
}

func (f *fakeGmailAPI) sendTotal() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sendCount
}

var corpusTestSenderEmails = map[string]string{
	CorpusRoleClient:     "client@example.test",
	CorpusRoleDistractor: "logo@example.test",
	CorpusRoleAP:         "ap@example.test",
}

func setupCorpusEngine(t *testing.T) (*Host, *pgxpool.Pool, string, string, *fakeGmailAPI) {
	t.Helper()
	sim := setupLiveSim(t)
	ctx := context.Background()
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("MigrateOnly: %v", err)
	}
	pool, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	fake := &fakeGmailAPI{byHeader: map[string]fakeSent{}}
	ts := httptest.NewServer(fake.handler())
	t.Cleanup(ts.Close)
	key := make([]byte, 32)
	for i := range key {
		key[i] = 7
	}
	vault, err := security.NewGmailVault("v1", map[string][]byte{"v1": key})
	if err != nil {
		t.Fatal(err)
	}
	h := &Host{
		Pool: pool,
		Cfg: Config{
			GmailBaseURL:       ts.URL,
			GoogleTokenURL:     ts.URL + "/token",
			GoogleClientID:     "cid",
			GoogleClientSecret: "secret",
			ClientSenderEmails: "client@example.test",
			OwnerEmail:         "ask@pithomlabs.com",
		},
		Vault: vault,
	}
	tenant := "tenant-corpus-engine"
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'Corpus Engine', 'ask@pithomlabs.com')`, tenant); err != nil {
		t.Fatal(err)
	}
	if err := store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		if err := store.UpsertGmailConnection(ctx, db, tenant, "ask@pithomlabs.com", "ct", "v1", "connected"); err != nil {
			return err
		}
		for role, email := range corpusTestSenderEmails {
			ct, version, err := vault.Encrypt([]byte("refresh-" + role))
			if err != nil {
				return err
			}
			if err := store.UpsertGmailConnectionByRole(ctx, db, tenant, role,
				"ask@pithomlabs.com", email, "sub-"+role, security.EncodeCiphertext(ct), version); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return h, pool, tenant, CorpusManifestHash(), fake
}

func ensureTestRun(t *testing.T, h *Host, tenant, hash string, generation int) {
	t.Helper()
	seeds := make([]store.CorpusSendSeed, 0, 14)
	for _, m := range CorpusManifest() {
		seeds = append(seeds, store.CorpusSendSeed{
			ScenarioID: "acme-invoice-dispute", ScenarioRevision: 1,
			Seq: m.Seq, SenderRole: m.SenderRole, SenderEmail: corpusTestSenderEmails[m.SenderRole],
			Recipient: "ask@pithomlabs.com", Subject: m.Subject, ThreadGroup: m.ThreadGroup,
			EffectID:        corpusEffectID(hash, generation, m.Seq),
			MessageIDHeader: corpusMessageIDHeader(hash, generation, m.Seq),
		})
	}
	if err := store.InTenantTx(context.Background(), h.Pool, tenant, func(db store.DB) error {
		return store.EnsureCorpusRun(context.Background(), db, tenant, hash, generation, seeds)
	}); err != nil {
		t.Fatal(err)
	}
}

func listTestRows(t *testing.T, h *Host, tenant, hash string, generation int) []store.CorpusSend {
	t.Helper()
	var rows []store.CorpusSend
	if err := store.InTenantReadTx(context.Background(), h.Pool, tenant, func(db store.DB) error {
		var lerr error
		rows, lerr = store.ListCorpusSends(context.Background(), db, tenant, hash, generation)
		return lerr
	}); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestCorpusEngineSendsThreadsAndSkipsApplied(t *testing.T) {
	h, _, tenant, hash, fake := setupCorpusEngine(t)
	ensureTestRun(t, h, tenant, hash, 1)
	ctx := context.Background()
	if err := h.runCorpusDeliveryLocked(ctx, tenant, hash, 1); err != nil {
		t.Fatalf("engine run: %v", err)
	}
	if got := fake.sendTotal(); got != 14 {
		t.Fatalf("gmail sends = %d, want 14", got)
	}
	rows := listTestRows(t, h, tenant, hash, 1)
	for _, row := range rows {
		if row.Status != "applied" || row.ProviderMessageID == "" || row.ProviderThreadID == "" {
			t.Fatalf("row seq=%d not applied cleanly: %+v", row.Seq, row)
		}
	}
	// Threading: seq2 joins seq1's thread; seq3 references seq1+seq2;
	// seq7 starts a new thread with no threadId request field.
	sends := fake.sends()
	thread1 := rows[0].ProviderThreadID
	if sends[1].threadIDReq != thread1 {
		t.Fatalf("seq2 threadId req = %q, want seq1 thread %q", sends[1].threadIDReq, thread1)
	}
	hdr1 := "<" + corpusMessageIDHeader(hash, 1, 1) + ">"
	hdr2 := "<" + corpusMessageIDHeader(hash, 1, 2) + ">"
	if !strings.Contains(sends[2].raw, "References: "+hdr1+" "+hdr2+"\r\n") {
		t.Fatalf("seq3 References header missing, raw:\n%s", sends[2].raw)
	}
	if !strings.Contains(sends[1].raw, "In-Reply-To: "+hdr1+"\r\n") {
		t.Fatalf("seq2 In-Reply-To missing, raw:\n%s", sends[1].raw)
	}
	if sends[6].threadIDReq != "" {
		t.Fatalf("seq7 (new thread) threadId req = %q, want empty", sends[6].threadIDReq)
	}
	// Rerun is a no-op for applied rows: duplicate prevention.
	if err := h.runCorpusDeliveryLocked(ctx, tenant, hash, 1); err != nil {
		t.Fatalf("engine rerun: %v", err)
	}
	if got := fake.sendTotal(); got != 14 {
		t.Fatalf("gmail sends after rerun = %d, want 14 (no duplicates)", got)
	}
}

func TestCorpusEngineReconcilesUnknownBeforeRetry(t *testing.T) {
	h, _, tenant, hash, fake := setupCorpusEngine(t)
	ensureTestRun(t, h, tenant, hash, 1)
	ctx := context.Background()
	// Simulate seq1 already delivered but outcome lost (unknown): the
	// fake Gmail already holds it under its Message-ID.
	hdr1 := corpusMessageIDHeader(hash, 1, 1)
	fake.mu.Lock()
	fake.byHeader[hdr1] = fakeSent{id: "gm-pre-1", threadID: "th-pre-1"}
	fake.mu.Unlock()
	if err := store.InTenantTx(ctx, h.Pool, tenant, func(db store.DB) error {
		return store.MarkCorpusSendByEffect(ctx, db, tenant, corpusEffectID(hash, 1, 1), "unknown", "", "", "transport timeout")
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.runCorpusDeliveryLocked(ctx, tenant, hash, 1); err != nil {
		t.Fatalf("engine run: %v", err)
	}
	if got := fake.sendTotal(); got != 13 {
		t.Fatalf("gmail sends = %d, want 13 (seq1 reconciled, not resent)", got)
	}
	rows := listTestRows(t, h, tenant, hash, 1)
	if rows[0].Status != "applied" || rows[0].ProviderMessageID != "gm-pre-1" || rows[0].ProviderThreadID != "th-pre-1" {
		t.Fatalf("row1 after reconcile = %+v", rows[0])
	}
	for _, row := range rows {
		if row.Status != "applied" {
			t.Fatalf("row seq=%d status = %q, want applied", row.Seq, row.Status)
		}
	}
	// Seq2 must thread onto the reconciled provider thread.
	sends := fake.sends()
	if len(sends) == 0 || sends[0].threadIDReq != "th-pre-1" {
		t.Fatalf("first wire send threadId = %+v, want th-pre-1", sends)
	}
}
