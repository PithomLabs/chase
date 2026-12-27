package evidence

import (
	"context"

	"github.com/pithomlabs/chase/internal/providers"
)

// SeedLocalProviders puts the four synthetic demo documents and their chunks
// into the explicitly local reference providers.
func SeedLocalProviders(box *providers.LocalBoxOps, pine *providers.LocalPineconeOps, tenantID, namespace string) {
	if namespace == "" {
		namespace = tenantID
	}
	var records []providers.VectorRecord
	for _, d := range DemoDocuments() {
		box.PutFileInFolder(d.BoxFileID, d.BoxVersionID, d.BoxFolderID, d.Title, d.Text())
		records = append(records, DemoChunks(d)...)
	}
	_, _ = pine.Upsert(context.Background(), providers.PineconeUpsertRequest{
		TenantID: tenantID, Namespace: namespace, Records: records,
	})
}
