package main

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/host"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/provisioning"
)

func isSpriteGateway(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return u.Scheme == "http" && strings.EqualFold(u.Hostname(), "sprite.internal") && strings.HasPrefix(u.Path, "/v1/gateway/")
}

func spriteNameFor(values map[string]string, key string) (string, error) {
	name := strings.TrimSpace(values[key])
	if name == "" {
		return "", fmt.Errorf("%s missing", key)
	}
	return name, nil
}

func stripeAPI(ctx context.Context, fly *provisioning.FlyClient, values map[string]string, method, path string, form url.Values) ([]byte, error) {
	base := strings.TrimRight(strings.TrimSpace(values["STRIPE_API_BASE_URL"]), "/")
	if base == "" {
		base = "https://api.stripe.com"
	}
	var body string
	if form != nil && len(form) > 0 {
		body = form.Encode()
	}
	if isSpriteGateway(base) {
		sprite, err := spriteNameFor(values, "CHASE_PROVIDER_WORKER_APP")
		if err != nil {
			return nil, err
		}
		headers := map[string]string{}
		if body != "" {
			headers["Content-Type"] = "application/x-www-form-urlencoded"
		}
		out, err := fly.SpriteCurlRaw(ctx, sprite, method, base+path, headers, body)
		if err != nil {
			return nil, err
		}
		return []byte(out), nil
	}
	secret := strings.TrimSpace(values["STRIPE_SECRET_KEY"])
	if secret == "" {
		return nil, fmt.Errorf("Stripe connector gateway or STRIPE_SECRET_KEY required")
	}
	if !strings.HasPrefix(base, "https://") {
		return nil, fmt.Errorf("Stripe API base must use HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Stripe request failed")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Stripe returned HTTP %d", resp.StatusCode)
	}
	return raw, nil
}

// ensureStripePrice reuses or creates the CHASE SaaS subscription product and
// monthly test price. It never touches invoice payment state.
func ensureStripePrice(ctx context.Context, fly *provisioning.FlyClient, values map[string]string) (string, error) {
	var products struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	raw, err := stripeAPI(ctx, fly, values, http.MethodGet, "/v1/products?limit=100", nil)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &products); err != nil {
		return "", fmt.Errorf("Stripe product list malformed")
	}
	productID := ""
	for _, p := range products.Data {
		if p.Name == "CHASE SaaS" {
			productID = p.ID
			break
		}
	}
	if productID == "" {
		form := url.Values{
			"name":        {"CHASE SaaS"},
			"description": {"CHASE SaaS subscription (standard plan)"},
		}
		raw, err = stripeAPI(ctx, fly, values, http.MethodPost, "/v1/products", form)
		if err != nil {
			return "", err
		}
		var created struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &created) != nil || created.ID == "" {
			return "", fmt.Errorf("Stripe product creation returned no id")
		}
		productID = created.ID
	}
	q := url.Values{"limit": {"100"}, "product": {productID}, "active": {"true"}}
	var prices struct {
		Data []struct {
			ID         string `json:"id"`
			Active     bool   `json:"active"`
			UnitAmount int64  `json:"unit_amount"`
			Currency   string `json:"currency"`
			Recurring  struct {
				Interval string `json:"interval"`
			} `json:"recurring"`
		} `json:"data"`
	}
	raw, err = stripeAPI(ctx, fly, values, http.MethodGet, "/v1/prices?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &prices); err != nil {
		return "", fmt.Errorf("Stripe price list malformed")
	}
	for _, p := range prices.Data {
		if p.Active && p.UnitAmount == 2900 && strings.EqualFold(p.Currency, "usd") && p.Recurring.Interval == "month" {
			return p.ID, nil
		}
	}
	form := url.Values{
		"product":             {productID},
		"unit_amount":         {"2900"},
		"currency":            {"usd"},
		"recurring[interval]": {"month"},
		"nickname":            {"CHASE Standard Monthly"},
	}
	raw, err = stripeAPI(ctx, fly, values, http.MethodPost, "/v1/prices", form)
	if err != nil {
		return "", err
	}
	var created struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &created) != nil || created.ID == "" {
		return "", fmt.Errorf("Stripe price creation returned no id")
	}
	return created.ID, nil
}

func pineconeGatewayRoot(values map[string]string) (root, indexName string, err error) {
	hostURL := strings.TrimRight(strings.TrimSpace(values["PINECONE_INDEX_HOST"]), "/")
	if hostURL == "" {
		return "", "", fmt.Errorf("PINECONE_INDEX_HOST missing")
	}
	indexName = strings.TrimSpace(values["PINECONE_INDEX_NAME"])
	if indexName == "" {
		indexName = "chase"
	}
	suffix := "/indexes/" + indexName
	if !strings.HasSuffix(hostURL, suffix) {
		return "", "", fmt.Errorf("PINECONE_INDEX_HOST must be the connector index URL ending in %s", suffix)
	}
	root = strings.TrimSuffix(hostURL, suffix)
	if !isSpriteGateway(root) {
		return "", "", fmt.Errorf("Pinecone seeding requires the verified Fly connector gateway")
	}
	return root, indexName, nil
}

func ensurePineconeIndex(ctx context.Context, fly *provisioning.FlyClient, values map[string]string) error {
	root, indexName, err := pineconeGatewayRoot(values)
	if err != nil {
		return err
	}
	sprite, err := spriteNameFor(values, "CHASE_PROVIDER_WORKER_APP")
	if err != nil {
		return err
	}
	indexReady := func() (bool, bool, error) {
		out, err := fly.SpriteCurlRaw(ctx, sprite, http.MethodGet, root+"/indexes", nil, "")
		if err != nil {
			return false, false, err
		}
		var doc struct {
			Indexes []map[string]any `json:"indexes"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			return false, false, fmt.Errorf("Pinecone index list malformed")
		}
		for _, idx := range doc.Indexes {
			name, _ := idx["name"].(string)
			if name != indexName {
				continue
			}
			ready := true
			if st, ok := idx["status"].(map[string]any); ok {
				if v, ok := st["ready"].(bool); ok {
					ready = v
				}
			}
			if v, ok := idx["ready"].(bool); ok {
				ready = v
			}
			return true, ready, nil
		}
		return false, false, nil
	}
	exists, ready, err := indexReady()
	if err != nil {
		return err
	}
	if !exists {
		body := map[string]any{
			"name": indexName,
			"deployment": map[string]any{
				"deployment_type": "managed", "cloud": "aws", "region": "us-east-1",
			},
			"schema": map[string]any{
				"fields": map[string]any{
					"text": map[string]any{"type": "string", "embed": map[string]any{}, "full_text_search": map[string]any{}},
				},
			},
			"read_capacity":       map[string]any{"mode": "OnDemand"},
			"deletion_protection": "disabled",
		}
		raw, _ := json.Marshal(body)
		if _, err := fly.SpriteCurl(ctx, sprite, http.MethodPost, root+"/indexes", map[string]string{"X-Pinecone-Api-Version": "2026-10"}, string(raw)); err != nil {
			return fmt.Errorf("Pinecone index creation failed: %w", err)
		}
		exists, ready = true, false
	}
	deadline := time.Now().Add(2 * time.Minute)
	var lastErr error
	for !ready {
		if time.Now().After(deadline) {
			if lastErr != nil {
				return fmt.Errorf("Pinecone index %s did not become ready: %w", indexName, lastErr)
			}
			return fmt.Errorf("Pinecone index %s did not become ready", indexName)
		}
		time.Sleep(5 * time.Second)
		var ierr error
		exists, ready, ierr = indexReady()
		if ierr != nil {
			// Transient gateway/list errors right after creation are
			// expected; keep polling until the deadline.
			lastErr = ierr
			continue
		}
		lastErr = nil
		if !exists {
			// Index list may lag creation; keep polling until deadline.
			continue
		}
	}
	return nil
}

type boxItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func boxListFolder(ctx context.Context, fly *provisioning.FlyClient, base, sprite, folderID string) ([]boxItem, error) {
	endpoint := base + "/folders/" + url.PathEscape(folderID) + "/items?fields=id,name,type&limit=100"
	out, err := fly.SpriteCurlRaw(ctx, sprite, http.MethodGet, endpoint, nil, "")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Entries []boxItem `json:"entries"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return nil, fmt.Errorf("Box folder listing malformed")
	}
	return doc.Entries, nil
}

func boxEnsureFolder(ctx context.Context, fly *provisioning.FlyClient, base, sprite, parentID, name string) (string, error) {
	items, err := boxListFolder(ctx, fly, base, sprite, parentID)
	if err != nil {
		return "", err
	}
	for _, it := range items {
		if it.Type == "folder" && it.Name == name {
			return it.ID, nil
		}
	}
	body, _ := json.Marshal(map[string]any{"name": name, "parent": map[string]string{"id": parentID}})
	out, err := fly.SpriteCurl(ctx, sprite, http.MethodPost, base+"/folders", nil, string(body))
	if err != nil {
		return "", fmt.Errorf("Box folder creation failed for %s", name)
	}
	var created struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(out), &created) != nil || created.ID == "" {
		return "", fmt.Errorf("Box folder creation returned no id for %s", name)
	}
	return created.ID, nil
}

type boxFileMeta struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	SHA1   string `json:"sha1"`
	Parent struct {
		ID string `json:"id"`
	} `json:"parent"`
	FileVersion struct {
		ID string `json:"id"`
	} `json:"file_version"`
}

func boxFileMetadata(ctx context.Context, fly *provisioning.FlyClient, base, sprite, fileID string) (boxFileMeta, error) {
	endpoint := base + "/files/" + url.PathEscape(fileID) + "?fields=id,name,sha1,file_version,parent"
	out, err := fly.SpriteCurlRaw(ctx, sprite, http.MethodGet, endpoint, nil, "")
	if err != nil {
		return boxFileMeta{}, err
	}
	var meta boxFileMeta
	if err := json.Unmarshal([]byte(out), &meta); err != nil || meta.ID != fileID || meta.FileVersion.ID == "" {
		return boxFileMeta{}, fmt.Errorf("Box file metadata malformed for %s", fileID)
	}
	return meta, nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func boxContentSHA256(ctx context.Context, fly *provisioning.FlyClient, base, sprite, fileID, versionID string) (string, error) {
	endpoint := base + "/files/" + url.PathEscape(fileID) + "/content?version=" + url.QueryEscape(versionID)
	script := "curl -sS --fail --max-time 45 " + shellSingleQuote(endpoint) + " | sha256sum | awk '{print $1}'"
	out, err := fly.SpriteExec(ctx, sprite, script, "")
	if err != nil {
		return "", err
	}
	sum := strings.ToLower(strings.TrimSpace(out))
	if len(sum) != 64 {
		return "", fmt.Errorf("Box content hash verification returned malformed digest")
	}
	return sum, nil
}

var safeFilePart = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func boxFileName(d evidence.DemoDocument) string {
	name := strings.TrimSpace(safeFilePart.ReplaceAllString(strings.ReplaceAll(d.Title, " ", "-"), "-"))
	name = strings.Trim(name, "-.")
	if name == "" {
		name = d.ID
	}
	return name + ".pdf"
}

// seedBoxDocuments creates/reuses the Box tenant root, uploads the four
// authoritative synthetic PDFs through the connector gateway, obtains the
// real file/version IDs and PDF-byte SHA-256, and returns chunk records.
func seedBoxDocuments(ctx context.Context, fly *provisioning.FlyClient, values map[string]string) (string, []host.LiveDocumentSeed, []providers.VectorRecord, error) {
	base := strings.TrimRight(strings.TrimSpace(values["BOX_API_BASE_URL"]), "/")
	uploadURL := strings.TrimRight(strings.TrimSpace(values["BOX_UPLOAD_URL"]), "/")
	if !isSpriteGateway(base) || !isSpriteGateway(uploadURL) || !strings.HasSuffix(base, "/2.0") {
		return "", nil, nil, fmt.Errorf("Box seeding requires the verified Fly connector gateway")
	}
	sprite, err := spriteNameFor(values, "CHASE_PROVIDER_WORKER_APP")
	if err != nil {
		return "", nil, nil, err
	}
	rootID, err := boxEnsureFolder(ctx, fly, base, sprite, "0", "CHASE Acme Studio Demo")
	if err != nil {
		return "", nil, nil, err
	}
	folderID, err := boxEnsureFolder(ctx, fly, base, sprite, rootID, "Acme Studio")
	if err != nil {
		return "", nil, nil, err
	}
	items, err := boxListFolder(ctx, fly, base, sprite, folderID)
	if err != nil {
		return "", nil, nil, err
	}
	existing := map[string]boxItem{}
	for _, it := range items {
		if it.Type == "file" {
			existing[it.Name] = it
		}
	}
	tmp, err := os.MkdirTemp("", "chase-box-seed-")
	if err != nil {
		return "", nil, nil, err
	}
	defer os.RemoveAll(tmp)
	var docs []host.LiveDocumentSeed
	var records []providers.VectorRecord
	uploadRoot := strings.TrimSuffix(uploadURL, "/content")
	for _, d := range evidence.DemoDocuments() {
		pdf := evidence.BuildPDF(d.Title, d.Pages)
		h256 := sha256.Sum256(pdf)
		h1 := sha1.Sum(pdf)
		wantSHA1 := hex.EncodeToString(h1[:])
		hash := hex.EncodeToString(h256[:])
		filename := boxFileName(d)
		local := filepath.Join(tmp, d.ID+".pdf")
		// 0644, not 0600: the file is uploaded root-owned into the Sprite
		// (mode preserved) and curl there runs as the unprivileged sprite
		// user, which cannot read a 0600 root-owned file. These are
		// synthetic demo documents, not secrets.
		if err := os.WriteFile(local, pdf, 0o644); err != nil {
			return "", nil, nil, err
		}
		remote := "/tmp/chase-seed-" + d.ID + ".pdf"
		fileID, versionID := "", ""
		if it, ok := existing[filename]; ok {
			meta, merr := boxFileMetadata(ctx, fly, base, sprite, it.ID)
			if merr != nil {
				return "", nil, nil, merr
			}
			if strings.EqualFold(meta.SHA1, wantSHA1) {
				fileID, versionID = it.ID, meta.FileVersion.ID
			} else {
				attrs := fmt.Sprintf(`{"name":%q}`, filename)
				endpoint := uploadRoot + "/" + url.PathEscape(it.ID) + "/content"
				if _, uerr := fly.SpriteMultipartUpload(ctx, sprite, endpoint, local, remote, attrs); uerr != nil {
					return "", nil, nil, fmt.Errorf("Box document version update failed for %s: %w", d.ID, uerr)
				}
				time.Sleep(750 * time.Millisecond)
				meta, merr = boxFileMetadata(ctx, fly, base, sprite, it.ID)
				if merr != nil {
					return "", nil, nil, merr
				}
				fileID, versionID = it.ID, meta.FileVersion.ID
			}
		} else {
			attrs := fmt.Sprintf(`{"name":%q,"parent":{"id":%q}}`, filename, folderID)
			out, uerr := fly.SpriteMultipartUpload(ctx, sprite, uploadURL, local, remote, attrs)
			if uerr != nil {
				return "", nil, nil, fmt.Errorf("Box document upload failed for %s: %w", d.ID, uerr)
			}
			var resp struct {
				Entries []boxItem `json:"entries"`
			}
			if json.Unmarshal([]byte(out), &resp) != nil || len(resp.Entries) == 0 || resp.Entries[0].ID == "" {
				return "", nil, nil, fmt.Errorf("Box upload response had no file id for %s", d.ID)
			}
			meta, merr := boxFileMetadata(ctx, fly, base, sprite, resp.Entries[0].ID)
			if merr != nil {
				return "", nil, nil, merr
			}
			fileID, versionID = meta.ID, meta.FileVersion.ID
		}
		gotHash, herr := boxContentSHA256(ctx, fly, base, sprite, fileID, versionID)
		if herr != nil {
			return "", nil, nil, herr
		}
		if gotHash != hash {
			return "", nil, nil, fmt.Errorf("Box document %s content hash mismatch", d.ID)
		}
		_, _ = fly.SpriteExec(ctx, sprite, "rm -f "+shellSingleQuote(remote), "")
		docs = append(docs, host.LiveDocumentSeed{
			ID: d.ID, Title: d.Title, Relationship: d.Relationship,
			BoxFolderID: folderID, BoxFileID: fileID, BoxVersionID: versionID,
			ContentHash: hash, PageCount: len(d.Pages),
		})
		for _, rec := range evidence.DemoChunks(d) {
			rec.BoxFileID = fileID
			rec.BoxVersionID = versionID
			rec.ContentHash = hash
			records = append(records, rec)
		}
	}
	return rootID, docs, records, nil
}

func pineconeNamespace(values map[string]string, tenant string) string {
	prefix := strings.TrimSpace(values["PINECONE_NAMESPACE_PREFIX"])
	if prefix == "" {
		return tenant
	}
	return prefix + tenant
}

func upsertPineconeRecords(ctx context.Context, fly *provisioning.FlyClient, values map[string]string, tenant string, records []providers.VectorRecord) error {
	indexHost := strings.TrimRight(strings.TrimSpace(values["PINECONE_INDEX_HOST"]), "/")
	if !isSpriteGateway(indexHost) {
		return fmt.Errorf("Pinecone seeding requires the verified Fly connector gateway")
	}
	sprite, err := spriteNameFor(values, "CHASE_PROVIDER_WORKER_APP")
	if err != nil {
		return err
	}
	body, err := providers.BuildPineconeUpsertDocuments(tenant, records)
	if err != nil {
		return err
	}
	ns := pineconeNamespace(values, tenant)
	endpoint := indexHost + "/namespaces/" + url.PathEscape(ns) + "/documents/upsert"
	out, err := fly.SpriteCurl(ctx, sprite, http.MethodPost, endpoint,
		map[string]string{"X-Pinecone-Api-Version": "2026-10"}, string(body))
	if err != nil {
		return err
	}
	var resp struct {
		UpsertedCount *int `json:"upserted_count"`
	}
	if json.Unmarshal([]byte(out), &resp) != nil || (resp.UpsertedCount != nil && *resp.UpsertedCount != len(records)) {
		return fmt.Errorf("Pinecone upsert response mismatch")
	}
	return nil
}

func verifyPineconeQuery(ctx context.Context, fly *provisioning.FlyClient, values map[string]string, tenant string) error {
	root, indexName, err := pineconeGatewayRoot(values)
	if err != nil {
		return err
	}
	_ = root
	_ = indexName
	indexHost := strings.TrimRight(strings.TrimSpace(values["PINECONE_INDEX_HOST"]), "/")
	sprite, err := spriteNameFor(values, "CHASE_PROVIDER_WORKER_APP")
	if err != nil {
		return err
	}
	ns := pineconeNamespace(values, tenant)
	endpoint := indexHost + "/namespaces/" + url.PathEscape(ns) + "/documents/search"
	body, _ := json.Marshal(map[string]any{
		"score_by": []map[string]any{{"type": "text", "fields": []string{"text"}, "query": "governing payment terms disputed invoice rate"}},
		"top_k":    4,
		"filter":   map[string]any{"tenant_id": map[string]any{"$eq": tenant}},
		"include_fields": []string{
			"text", "tenant_id", "document_id", "box_file_id", "box_version_id", "content_hash", "chunk_id", "page", "section",
		},
	})
	deadline := time.Now().Add(90 * time.Second)
	for {
		out, err := fly.SpriteCurl(ctx, sprite, http.MethodPost, endpoint,
			map[string]string{"X-Pinecone-Api-Version": "2026-10"}, string(body))
		if err == nil {
			var resp struct {
				Matches []map[string]any `json:"matches"`
			}
			if json.Unmarshal([]byte(out), &resp) == nil && len(resp.Matches) > 0 {
				for _, m := range resp.Matches {
					if tid, _ := m["tenant_id"].(string); tid != tenant {
						return fmt.Errorf("Pinecone verification returned cross-tenant metadata")
					}
					if ch, _ := m["content_hash"].(string); ch == "" {
						return fmt.Errorf("Pinecone verification hit missing content hash")
					}
				}
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("Pinecone index %s returned no verified evidence matches", indexName)
		}
		time.Sleep(10 * time.Second)
	}
}
