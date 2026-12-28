// Package benchmarks exposes the embedded, runtime-safe benchmark corpus
// files (schemas, templates, and scenarios). It intentionally contains
// no evaluation data: ground truth lives in a separate out-of-tree
// evaluation directory and is never embedded into shipped binaries.
// The runtime loader in internal/benchmark consumes this FS.
package benchmarks

import "embed"

// FS is the embedded runtime corpus tree.
// Paths: schema/, templates/, scenarios/<id>/...
//
//go:embed schema templates scenarios
var FS embed.FS
