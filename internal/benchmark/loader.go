// Package benchmark is the runtime-safe benchmark corpus loader and
// adapter. It reads only runtime scenario data (case facts,
// correspondence, documents, delivery manifest) from the embedded
// benchmarks/ tree. Evaluation ground truth lives outside that tree
// and is loaded exclusively by the evaluator package; this package
// must never import it.
package benchmark

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/mail"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/pithomlabs/chase/benchmarks"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
)

// CaseFacts are the initial business facts of a scenario, visible to
// runtime code. Expected outcomes never appear here.
type CaseFacts struct {
	TenantID        string `yaml:"tenant_id"`
	TenantName      string `yaml:"tenant_name"`
	ClientID        string `yaml:"client_id"`
	ClientName      string `yaml:"client_name"`
	ClientContact   string `yaml:"client_contact_email"`
	InvoiceID       string `yaml:"invoice_id"`
	InvoiceNumber   string `yaml:"invoice_number"`
	AmountMinor     int64  `yaml:"amount_minor"`
	Currency        string `yaml:"currency"`
	DueDate         string `yaml:"due_date"`
	PaymentState    string `yaml:"payment_state"`
	CollectionState string `yaml:"collection_state"`
}

type senderRoleDecl struct {
	FixtureFrom string `yaml:"fixture_from"`
}

type scenarioFile struct {
	ID             string                    `yaml:"id"`
	Name           string                    `yaml:"name"`
	Revision       int                       `yaml:"revision"`
	GoverningSOWID string                    `yaml:"governing_sow_id"`
	Case           CaseFacts                 `yaml:"case"`
	SenderRoles    map[string]senderRoleDecl `yaml:"sender_roles"`
	Receiver       struct {
		FixtureTo string `yaml:"fixture_to"`
	} `yaml:"receiver"`
}

// Conversation is one logical correspondence thread in delivery order.
type Conversation struct {
	ID         string   `yaml:"id"`
	Subject    string   `yaml:"subject"`
	SenderRole string   `yaml:"sender_role"`
	MessageIDs []string `yaml:"message_ids"`
}

type manifestFile struct {
	RecipientRole string         `yaml:"recipient_role"`
	Conversations []Conversation `yaml:"conversations"`
}

// RuntimeMessage is one correspondence entry resolved with fixture
// addressing for local/benchmark use. Live delivery resolving uses
// environment-configured addresses instead (see host corpus flow).
type RuntimeMessage struct {
	ID             string
	Seq            int
	ConversationID string
	SenderRole     string
	From           string
	To             string
	Subject        string
	Snippet        string
	Body           string
	ReceivedAt     time.Time
}

// RuntimeDocument is one source document with Box provenance; Pages
// split on [[page-break]] marker lines.
type RuntimeDocument struct {
	ID           string
	Title        string
	Relationship string
	BoxFolderID  string
	BoxFileID    string
	BoxVersionID string
	Pages        []string
}

func (d RuntimeDocument) Text() string { return strings.Join(d.Pages, "\n\f\n") }

func (d RuntimeDocument) ContentHash() string {
	sum := sha256.Sum256([]byte(d.Text()))
	return hex.EncodeToString(sum[:])
}

// Scenario is a fully validated runtime view of one benchmark scenario.
type Scenario struct {
	ID              string
	Name            string
	Revision        int
	GoverningSOWID  string
	Case            CaseFacts
	Recipient       string // fixture receiver address
	Conversations   []Conversation
	Messages        []RuntimeMessage // seq order
	Documents       []RuntimeDocument
	LockHash        string
	DigestAlgorithm string
}

var (
	scenarioIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	messageIDPattern  = regexp.MustCompile(`^msg-[0-9]+$`)
)

// ReferenceScenarioID is the canonical demo scenario consumed by the
// live sender automation and local fixtures.
const ReferenceScenarioID = "acme-invoice-dispute"

// LoadEmbedded loads a scenario from the embedded benchmarks tree.
func LoadEmbedded(scenarioID string) (*Scenario, error) {
	return Load(benchmarks.FS, path.Join("scenarios", scenarioID))
}

// Load parses and validates the scenario rooted at root in fsys.
func Load(fsys fs.FS, root string) (*Scenario, error) {
	rawScenario, err := fs.ReadFile(fsys, path.Join(root, "scenario.yaml"))
	if err != nil {
		return nil, fmt.Errorf("benchmark: read scenario.yaml: %w", err)
	}
	var sf scenarioFile
	if err := yaml.Unmarshal(rawScenario, &sf); err != nil {
		return nil, fmt.Errorf("benchmark: parse scenario.yaml: %w", err)
	}
	if err := validateScenarioFile(&sf); err != nil {
		return nil, err
	}
	rawManifest, err := fs.ReadFile(fsys, path.Join(root, "manifest.yaml"))
	if err != nil {
		return nil, fmt.Errorf("benchmark: read manifest.yaml: %w", err)
	}
	var mf manifestFile
	if err := yaml.Unmarshal(rawManifest, &mf); err != nil {
		return nil, fmt.Errorf("benchmark: parse manifest.yaml: %w", err)
	}
	if err := validateManifest(&mf, &sf); err != nil {
		return nil, err
	}
	messages, err := loadCorrespondence(fsys, root, &sf, &mf)
	if err != nil {
		return nil, err
	}
	documents, err := loadDocuments(fsys, root)
	if err != nil {
		return nil, err
	}
	if err := validateGoverningReference(&sf, documents); err != nil {
		return nil, err
	}
	lockHash, err := VerifiedLock(fsys, root, sf.ID, sf.Revision)
	if err != nil {
		return nil, err
	}
	return &Scenario{
		ID: sf.ID, Name: sf.Name, Revision: sf.Revision, GoverningSOWID: sf.GoverningSOWID, Case: sf.Case,
		Recipient: sf.Receiver.FixtureTo, Conversations: mf.Conversations,
		Messages: messages, Documents: documents, LockHash: lockHash, DigestAlgorithm: DigestAlgorithm,
	}, nil
}

// Identity returns the canonical typed identity of this loaded,
// lock-verified scenario revision.
func (s *Scenario) Identity() domain.ScenarioIdentity {
	return domain.ScenarioIdentity{
		ScenarioID: s.ID, Revision: s.Revision,
		DigestAlgorithm: s.DigestAlgorithm, ContentDigest: s.LockHash,
	}
}

// GmailMessages adapts the runtime view to provider message refs with
// logical conversation IDs as thread IDs (local/benchmark use only;
// live Gmail IDs are recorded separately as delivery evidence).
func (s *Scenario) GmailMessages() []providers.GmailMessage {
	out := make([]providers.GmailMessage, 0, len(s.Messages))
	for _, m := range s.Messages {
		out = append(out, providers.GmailMessage{
			ID: m.ID, ThreadID: m.ConversationID, From: m.From, To: m.To,
			Subject: m.Subject, Snippet: m.Snippet, Body: m.Body, ReceivedAt: m.ReceivedAt,
		})
	}
	return out
}

// ComputeLock returns the deterministic content hash of a scenario:
// sha256 over sorted "path NUL len NUL bytes NUL" records for every
// file under root except corpus.lock itself.
func ComputeLock(fsys fs.FS, root string) (string, error) {
	var files []string
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path.Base(p) == "corpus.lock" {
			return nil
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("benchmark: walk scenario for lock: %w", err)
	}
	sort.Strings(files)
	h := sha256.New()
	for _, p := range files {
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return "", fmt.Errorf("benchmark: read %s for lock: %w", p, err)
		}
		rel := strings.TrimPrefix(p, root+"/")
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(data))
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// LockVersion is the current corpus.lock format version.
const LockVersion = 2

// DigestAlgorithm identifies the content-digest algorithm recorded in
// the lock. Changing the algorithm is a new versioned scheme, never a
// silent substitution.
const DigestAlgorithm = "sha256-sorted-paths-v1"

// FormatLock renders a v2 corpus.lock recording scenario identity and
// content integrity as separate fields.
func FormatLock(scenarioID string, revision int, digest string) string {
	return fmt.Sprintf("lock_version: %d\nscenario_id: %s\nscenario_revision: %d\ndigest_algorithm: %s\ncontent_digest: %s\n",
		LockVersion, scenarioID, revision, DigestAlgorithm, digest)
}

type lockFile struct {
	LockVersion      int    `yaml:"lock_version"`
	ScenarioID       string `yaml:"scenario_id"`
	ScenarioRevision int    `yaml:"scenario_revision"`
	DigestAlgorithm  string `yaml:"digest_algorithm"`
	ContentDigest    string `yaml:"content_digest"`
}

// VerifiedLock computes the content digest and verifies corpus.lock
// (v2) agrees on scenario ID, revision, algorithm, and digest. The
// digest proves integrity only; it is never the scenario identity.
func VerifiedLock(fsys fs.FS, root string, scenarioID string, revision int) (string, error) {
	computed, err := ComputeLock(fsys, root)
	if err != nil {
		return "", err
	}
	recorded, err := fs.ReadFile(fsys, path.Join(root, "corpus.lock"))
	if err != nil {
		return "", fmt.Errorf("benchmark: read corpus.lock: %w", err)
	}
	var lf lockFile
	if err := yaml.Unmarshal(recorded, &lf); err != nil {
		return "", fmt.Errorf("benchmark: parse corpus.lock: %w", err)
	}
	switch {
	case lf.LockVersion != LockVersion:
		return "", fmt.Errorf("benchmark: corpus.lock version %d unsupported (want %d); regenerate the lock", lf.LockVersion, LockVersion)
	case lf.ScenarioID != scenarioID || lf.ScenarioRevision != revision:
		return "", fmt.Errorf("benchmark: corpus.lock identity %s/rev%d does not match scenario.yaml %s/rev%d", lf.ScenarioID, lf.ScenarioRevision, scenarioID, revision)
	case lf.DigestAlgorithm != DigestAlgorithm:
		return "", fmt.Errorf("benchmark: corpus.lock digest_algorithm %q unsupported (want %q)", lf.DigestAlgorithm, DigestAlgorithm)
	case lf.ContentDigest != computed:
		return "", fmt.Errorf("benchmark: corpus.lock content_digest mismatch: recorded %s, computed %s (create a new scenario revision for intentional content changes)", lf.ContentDigest, computed)
	}
	return computed, nil
}

func validEmail(s string) bool {
	addr, err := mail.ParseAddress(strings.TrimSpace(s))
	return err == nil && addr.Address == strings.TrimSpace(s)
}

func validateScenarioFile(sf *scenarioFile) error {
	if !scenarioIDPattern.MatchString(sf.ID) {
		return fmt.Errorf("benchmark: scenario id %q is invalid", sf.ID)
	}
	if strings.TrimSpace(sf.Name) == "" {
		return fmt.Errorf("benchmark: scenario name is required")
	}
	if sf.Revision < 1 {
		return fmt.Errorf("benchmark: scenario revision must be >= 1")
	}
	c := &sf.Case
	for field, v := range map[string]string{
		"case.tenant_id": c.TenantID, "case.client_id": c.ClientID,
		"case.client_name": c.ClientName, "case.invoice_id": c.InvoiceID,
		"case.invoice_number": c.InvoiceNumber,
	} {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("benchmark: scenario %s is required", field)
		}
	}
	if !validEmail(c.ClientContact) {
		return fmt.Errorf("benchmark: case.client_contact_email %q is not a plain mailbox", c.ClientContact)
	}
	if c.AmountMinor < 0 {
		return fmt.Errorf("benchmark: case.amount_minor must be >= 0")
	}
	if len(c.Currency) != 3 {
		return fmt.Errorf("benchmark: case.currency must be a 3-letter code")
	}
	if _, err := time.Parse("2006-01-02", c.DueDate); err != nil {
		return fmt.Errorf("benchmark: case.due_date %q is invalid: %w", c.DueDate, err)
	}
	if c.PaymentState != "unpaid" && c.PaymentState != "paid" {
		return fmt.Errorf("benchmark: case.payment_state %q invalid", c.PaymentState)
	}
	switch c.CollectionState {
	case "disputed", "paused", "current":
	default:
		return fmt.Errorf("benchmark: case.collection_state %q invalid", c.CollectionState)
	}
	if len(sf.SenderRoles) == 0 {
		return fmt.Errorf("benchmark: sender_roles must declare at least one role")
	}
	for role, decl := range sf.SenderRoles {
		if !scenarioIDPattern.MatchString(role) {
			return fmt.Errorf("benchmark: sender role name %q is invalid", role)
		}
		if !validEmail(decl.FixtureFrom) {
			return fmt.Errorf("benchmark: sender_roles.%s.fixture_from %q is not a plain mailbox", role, decl.FixtureFrom)
		}
	}
	if !validEmail(sf.Receiver.FixtureTo) {
		return fmt.Errorf("benchmark: receiver.fixture_to %q is not a plain mailbox", sf.Receiver.FixtureTo)
	}
	return nil
}

// validateGoverningReference enforces referential integrity between
// the declared governing_sow_id and the loaded documents. The
// governing_sow_id names the local governing-SOW row seeded from the
// scenario's single governing document; it may equal that document's
// ID (template/testdata style) or be a distinct row ID (embedded
// scenarios). Absence must be explicit: a governing document without
// a declared governing_sow_id, or a declared ID with no governing
// document, is a load error rather than a synthesized fallback.
func validateGoverningReference(sf *scenarioFile, docs []RuntimeDocument) error {
	var governing []RuntimeDocument
	for _, d := range docs {
		if d.Relationship == "governing_sow" {
			governing = append(governing, d)
		}
	}
	if len(governing) > 1 {
		ids := make([]string, 0, len(governing))
		for _, d := range governing {
			ids = append(ids, d.ID)
		}
		return fmt.Errorf("benchmark: multiple governing_sow documents %v; at most one governing document is loadable", ids)
	}
	declared := strings.TrimSpace(sf.GoverningSOWID)
	if declared == "" {
		if len(governing) == 1 {
			return fmt.Errorf("benchmark: governing document %q present but governing_sow_id is not declared; declare it or remove the governing document (absence must be explicit)", governing[0].ID)
		}
		return nil
	}
	// Declared ID naming an existing non-governing document is a
	// wrong-relationship reference.
	for _, d := range docs {
		if d.ID == declared && d.Relationship != "governing_sow" {
			return fmt.Errorf("benchmark: governing_sow_id %q references document %q with wrong relationship %q, want governing_sow", declared, d.ID, d.Relationship)
		}
	}
	if len(governing) == 0 {
		return fmt.Errorf("benchmark: governing_sow_id %q declared but no governing_sow document exists (dangling reference)", declared)
	}
	return nil
}

func validateManifest(mf *manifestFile, sf *scenarioFile) error {
	if strings.TrimSpace(mf.RecipientRole) == "" {
		return fmt.Errorf("benchmark: manifest.recipient_role is required")
	}
	if len(mf.Conversations) == 0 {
		return fmt.Errorf("benchmark: manifest.conversations must be non-empty")
	}
	seenIDs := map[string]bool{}
	seenMessages := map[string]bool{}
	for _, conv := range mf.Conversations {
		if !scenarioIDPattern.MatchString(conv.ID) {
			return fmt.Errorf("benchmark: conversation id %q is invalid", conv.ID)
		}
		if seenIDs[conv.ID] {
			return fmt.Errorf("benchmark: duplicate conversation id %q", conv.ID)
		}
		seenIDs[conv.ID] = true
		if strings.TrimSpace(conv.Subject) == "" {
			return fmt.Errorf("benchmark: conversation %s subject is required", conv.ID)
		}
		if _, ok := sf.SenderRoles[conv.SenderRole]; !ok {
			return fmt.Errorf("benchmark: conversation %s sender_role %q is not declared in scenario.yaml", conv.ID, conv.SenderRole)
		}
		if len(conv.MessageIDs) == 0 {
			return fmt.Errorf("benchmark: conversation %s must list at least one message", conv.ID)
		}
		for _, mid := range conv.MessageIDs {
			if seenMessages[mid] {
				return fmt.Errorf("benchmark: message %s listed more than once in manifest", mid)
			}
			seenMessages[mid] = true
		}
	}
	return nil
}

type correspondenceFrontMatter struct {
	ID           string `yaml:"id"`
	Seq          int    `yaml:"seq"`
	Conversation string `yaml:"conversation"`
	SenderRole   string `yaml:"sender_role"`
	Direction    string `yaml:"direction"`
	Subject      string `yaml:"subject"`
	ReceivedAt   string `yaml:"received_at"`
}

func splitFrontMatter(content string) (fm, body string, err error) {
	if !strings.HasPrefix(content, "---\n") {
		return "", "", fmt.Errorf("missing opening front-matter fence")
	}
	rest := content[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		return "", "", fmt.Errorf("missing closing front-matter fence")
	}
	return rest[:idx], rest[idx+len("\n---\n"):], nil
}

func loadCorrespondence(fsys fs.FS, root string, sf *scenarioFile, mf *manifestFile) ([]RuntimeMessage, error) {
	dir := path.Join(root, "correspondence")
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("benchmark: read correspondence dir: %w", err)
	}
	convByID := map[string]Conversation{}
	manifestOrder := map[string]int{}
	order := 0
	for _, conv := range mf.Conversations {
		convByID[conv.ID] = conv
		for _, mid := range conv.MessageIDs {
			manifestOrder[mid] = order
			order++
		}
	}
	seenSeq := map[int]bool{}
	seenID := map[string]bool{}
	var messages []RuntimeMessage
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		fmText, body, err := splitFrontMatter(string(raw))
		if err != nil {
			return nil, fmt.Errorf("benchmark: correspondence/%s: %w", e.Name(), err)
		}
		var fm correspondenceFrontMatter
		if err := yaml.Unmarshal([]byte(fmText), &fm); err != nil {
			return nil, fmt.Errorf("benchmark: correspondence/%s front matter: %w", e.Name(), err)
		}
		body = strings.TrimSpace(body)
		if !messageIDPattern.MatchString(fm.ID) {
			return nil, fmt.Errorf("benchmark: correspondence/%s id %q invalid", e.Name(), fm.ID)
		}
		if seenID[fm.ID] {
			return nil, fmt.Errorf("benchmark: duplicate message id %s", fm.ID)
		}
		seenID[fm.ID] = true
		if fm.Seq < 1 || seenSeq[fm.Seq] {
			return nil, fmt.Errorf("benchmark: correspondence/%s seq %d duplicate or invalid", e.Name(), fm.Seq)
		}
		seenSeq[fm.Seq] = true
		conv, ok := convByID[fm.Conversation]
		if !ok {
			return nil, fmt.Errorf("benchmark: correspondence/%s conversation %q not in manifest", e.Name(), fm.Conversation)
		}
		if fm.Direction == "inbound" && fm.SenderRole != conv.SenderRole {
			return nil, fmt.Errorf("benchmark: correspondence/%s sender_role %q != conversation %s role %q", e.Name(), fm.SenderRole, conv.ID, conv.SenderRole)
		}
		if fm.Direction != "inbound" && fm.Direction != "outbound" {
			return nil, fmt.Errorf("benchmark: correspondence/%s direction %q invalid (want inbound or outbound)", e.Name(), fm.Direction)
		}
		if fm.Direction == "outbound" && fm.SenderRole != mf.RecipientRole {
			return nil, fmt.Errorf("benchmark: correspondence/%s outbound sender_role %q must equal the recipient role %q", e.Name(), fm.SenderRole, mf.RecipientRole)
		}
		if strings.TrimSpace(fm.Subject) == "" || body == "" {
			return nil, fmt.Errorf("benchmark: correspondence/%s subject and body are required", e.Name())
		}
		receivedAt, err := time.Parse(time.RFC3339, fm.ReceivedAt)
		if err != nil {
			return nil, fmt.Errorf("benchmark: correspondence/%s received_at: %w", e.Name(), err)
		}
		if _, ok := manifestOrder[fm.ID]; !ok {
			return nil, fmt.Errorf("benchmark: correspondence/%s id %s not listed in manifest", e.Name(), fm.ID)
		}
		snippet := body
		if runes := []rune(snippet); len(runes) > 120 {
			snippet = string(runes[:120])
		}
		from, to := sf.SenderRoles[fm.SenderRole].FixtureFrom, sf.Receiver.FixtureTo
		if fm.Direction == "outbound" {
			from, to = sf.Receiver.FixtureTo, sf.Case.ClientContact
		}
		messages = append(messages, RuntimeMessage{
			ID: fm.ID, Seq: fm.Seq, ConversationID: fm.Conversation,
			SenderRole: fm.SenderRole, From: from,
			To: to, Subject: fm.Subject, Snippet: snippet,
			Body: body, ReceivedAt: receivedAt,
		})
	}
	sort.Slice(messages, func(i, j int) bool { return messages[i].Seq < messages[j].Seq })
	for i, m := range messages {
		if m.Seq != i+1 {
			return nil, fmt.Errorf("benchmark: message seq values must be contiguous 1..%d (found %d at position %d)", len(messages), m.Seq, i+1)
		}
	}
	// Manifest order must equal seq order within each conversation.
	byConv := map[string][]RuntimeMessage{}
	for _, m := range messages {
		byConv[m.ConversationID] = append(byConv[m.ConversationID], m)
	}
	for _, conv := range mf.Conversations {
		got := byConv[conv.ID]
		if len(got) != len(conv.MessageIDs) {
			return nil, fmt.Errorf("benchmark: conversation %s manifest lists %d messages, files contain %d", conv.ID, len(conv.MessageIDs), len(got))
		}
		for i, mid := range conv.MessageIDs {
			if got[i].ID != mid {
				return nil, fmt.Errorf("benchmark: conversation %s order mismatch at %d: manifest %s, file seq %s", conv.ID, i, mid, got[i].ID)
			}
		}
	}
	if len(seenID) != len(manifestOrder) {
		return nil, fmt.Errorf("benchmark: correspondence files (%d) and manifest message list (%d) differ", len(seenID), len(manifestOrder))
	}
	return messages, nil
}

type documentFrontMatter struct {
	ID           string `yaml:"id"`
	Title        string `yaml:"title"`
	Relationship string `yaml:"relationship"`
	BoxFolderID  string `yaml:"box_folder_id"`
	BoxFileID    string `yaml:"box_file_id"`
	BoxVersionID string `yaml:"box_version_id"`
}

const pageBreakMarker = "[[page-break]]"

func loadDocuments(fsys fs.FS, root string) ([]RuntimeDocument, error) {
	dir := path.Join(root, "documents")
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("benchmark: read documents dir: %w", err)
	}
	seen := map[string]bool{}
	var docs []RuntimeDocument
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		fmText, body, err := splitFrontMatter(string(raw))
		if err != nil {
			return nil, fmt.Errorf("benchmark: documents/%s: %w", e.Name(), err)
		}
		var fm documentFrontMatter
		if err := yaml.Unmarshal([]byte(fmText), &fm); err != nil {
			return nil, fmt.Errorf("benchmark: documents/%s front matter: %w", e.Name(), err)
		}
		for field, v := range map[string]string{
			"id": fm.ID, "title": fm.Title, "relationship": fm.Relationship,
			"box_folder_id": fm.BoxFolderID, "box_file_id": fm.BoxFileID, "box_version_id": fm.BoxVersionID,
		} {
			if strings.TrimSpace(v) == "" {
				return nil, fmt.Errorf("benchmark: documents/%s %s is required", e.Name(), field)
			}
		}
		if seen[fm.ID] {
			return nil, fmt.Errorf("benchmark: duplicate document id %s", fm.ID)
		}
		seen[fm.ID] = true
		var pages []string
		for _, seg := range strings.Split(body, "\n"+pageBreakMarker+"\n") {
			if page := strings.TrimSpace(seg); page != "" {
				pages = append(pages, page)
			}
		}
		if len(pages) == 0 {
			return nil, fmt.Errorf("benchmark: documents/%s has no content pages", e.Name())
		}
		docs = append(docs, RuntimeDocument{
			ID: fm.ID, Title: fm.Title, Relationship: fm.Relationship,
			BoxFolderID: fm.BoxFolderID, BoxFileID: fm.BoxFileID,
			BoxVersionID: fm.BoxVersionID, Pages: pages,
		})
	}
	// ReadDir order (filename-sorted) is deterministic; callers needing a
	// semantic document order (e.g. governing SOW first) apply their own.
	return docs, nil
}

// ParseSeq is a small helper for tests/tools correlating file names.
func ParseSeq(id string) (int, error) {
	parts := strings.Split(id, "-")
	if len(parts) != 2 {
		return 0, fmt.Errorf("benchmark: message id %q malformed", id)
	}
	return strconv.Atoi(parts[1])
}
