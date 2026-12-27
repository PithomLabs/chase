## prompt

so if I want to abstract away the differences among vector search products into a Go library how exactly would this codebase do that? the goal is not to reinvent the wheel of common operations that are typical of using vector search (expand vector search into its generalized function or purpose)


## eino

This maps directly onto Eino's component abstraction pattern — the same three-interface split used for `ChatModel`/`Tool`/`Retriever` generalizes cleanly to "generalized vector search." Here's how.

## The generalized shape of "vector search" in Eino

Eino decomposes vector search into three independent, composable component interfaces rather than one monolithic "VectorStore" interface:

1. **`embedding.Embedder`** — turns text into vectors. One method: `EmbedStrings(ctx, texts, opts...) ([][]float64, error)` [1](#1-0) . The doc comment explicitly states both `Indexer` and `Retriever` depend on this same abstraction and must share the same model to keep vector spaces compatible [2](#1-1) .

2. **`indexer.Indexer`** — writes data into the backend. One method: `Store(ctx, docs, opts...) (ids []string, err error)` [3](#1-2) . It optionally takes an `Embedding` to generate vectors before storing, plus `Index`/`SubIndexes` options to target a specific backend index or logical partition [4](#1-3) .

3. **`retriever.Retriever`** — reads/searches the backend. One method: `Retrieve(ctx, query string, opts...) ([]*schema.Document, error)` [5](#1-4) . Its `Options` generalize the common knobs across *any* vector search product: `TopK` (result cap), `ScoreThreshold` (similarity cutoff, a filter not a sort), `Index`/`SubIndex` (which backend index/partition to search), `Embedding` (query vectorizer), and `DSLInfo` (an escape hatch — a `map[string]any` for backend-specific filter/query expressions) [6](#1-5) .

This is the key generalization: **the common operations of vector search are TopK, score thresholding, index/namespace selection, and embedding-based query conversion — everything else (DSL, auth, connection config) is implementation-specific and escapes through either constructor config or `WrapImplSpecificOptFn`/`GetImplSpecificOptions`** [7](#1-6) , [8](#1-7) .

## Why split into three interfaces instead of one

This separation lets you mix and match: one embedder shared by an indexer and retriever pointed at different backends, or a retriever with no embedder at all (e.g. keyword/BM25-only backends don't need `Embedding`, since `Embedding` is optional in `Options`). It also means a new vector DB only needs to implement `Store` and `Retrieve` as thin adapters — all orchestration, callback instrumentation, and streaming plumbing is handled generically by the framework, since these are the same primitives used to wire any component into a graph node: `toEmbeddingNode`, `toIndexerNode`, `toRetrieverNode` all go through the same generic `toComponentNode` helper [9](#1-8) .

## Composition is where "not reinventing the wheel" shows up concretely

Beyond the bare interfaces, `eino` ships ready-made *flows* that wrap a `retriever.Retriever` with generalized patterns common to all vector search backends:

- **`flow/retriever/multiquery`** — rewrites one query into several (optionally via an LLM) and fuses results, useful for recall improvement regardless of backend [10](#1-9) .
- **`flow/retriever/router`** — fans a query out to multiple named retrievers (e.g. different indexes/backends) and reciprocal-rank-fuses (`rrf`) the results, again backend-agnostic [11](#1-10) .
- **`flow/retriever/utils`** — generic concurrent-retrieve-with-callback helper used by the above flows [12](#1-11) .

These flows operate purely against the `retriever.Retriever` interface, so they work unchanged no matter which vector product sits underneath — this is exactly the "generalize the common operations, don't reinvent them per-backend" pattern you're after.

## Orchestration glue

Once you implement `Embedder`/`Indexer`/`Retriever` for a given backend, they plug straight into `compose.Graph`/`Chain`/`Workflow` via `AddEmbeddingNode`, `AddIndexerNode`, `AddRetrieverNode` [13](#1-12) , and call-time options are threaded in uniformly via `compose.WithEmbeddingOption`/`WithRetrieverOption`/`WithLoaderOption` [14](#1-13) . Callback instrumentation (`OnStart`/`OnEnd`/`OnError`) and type tagging (`components.ComponentOfEmbedding`, `ComponentOfIndexer`, `ComponentOfRetriever`) come free through `components.Typer`/`Checker` [15](#1-14) .

## If you want to actually build this

If your goal is a standalone Go library (not necessarily depending on all of Eino's ADK/graph machinery), the practical takeaway is: copy the three-interface shape (`Embedder`, `Indexer`, `Retriever`) and the generalized `Options` struct fields (`TopK`, `ScoreThreshold`, `Index`/`SubIndex`, `DSLInfo` escape hatch) — that's the part of this codebase that is genuinely the "generalized function of vector search," independent of any orchestration framework. The actual concrete backend adapters (OpenAI embeddings, vikingdb, Elasticsearch, etc.) live in the separate `eino-ext` repo, not in `eino` itself [16](#1-15) , so that repo is a better reference for how real backend-specific option structs (`WrapImplSpecificOptFn`) are typically filled in practice.

### Citations

**File:** components/embedding/interface.go (L32-34)
```go
// Both [Indexer] and [Retriever] use an Embedder to convert documents and
// queries into vectors. They must share the exact same model — mismatched
// dimensions or model families break semantic similarity.
```

**File:** components/embedding/interface.go (L37-39)
```go
type Embedder interface {
	EmbedStrings(ctx context.Context, texts []string, opts ...Option) ([][]float64, error) // invoke
}
```

**File:** components/indexer/interface.go (L38-41)
```go
type Indexer interface {
	// Store stores the documents and returns their assigned IDs.
	Store(ctx context.Context, docs []*schema.Document, opts ...Option) (ids []string, err error) // invoke
}
```

**File:** components/indexer/option.go (L21-29)
```go
// Options is the options for the indexer.
type Options struct {
	// Index is the index for the indexer, index in different indexers may be different.
	Index *string
	// SubIndexes is the sub indexes to be indexed.
	SubIndexes []string
	// Embedding is the embedding component.
	Embedding embedding.Embedder
}
```

**File:** components/indexer/option.go (L89-112)
```go
func WrapImplSpecificOptFn[T any](optFn func(*T)) Option {
	return Option{
		implSpecificOptFn: optFn,
	}
}

// GetImplSpecificOptions extracts implementation-specific options from opts,
// merging onto base. Call alongside [GetCommonOptions] inside Store.
func GetImplSpecificOptions[T any](base *T, opts ...Option) *T {
	if base == nil {
		base = new(T)
	}

	for i := range opts {
		opt := opts[i]
		if opt.implSpecificOptFn != nil {
			optFn, ok := opt.implSpecificOptFn.(func(*T))
			if ok {
				optFn(base)
			}
		}
	}

	return base
```

**File:** components/retriever/interface.go (L48-50)
```go
type Retriever interface {
	Retrieve(ctx context.Context, query string, opts ...Option) ([]*schema.Document, error)
}
```

**File:** components/retriever/option.go (L21-37)
```go
// Options is the options for the retriever.
type Options struct {
	// Index is the index for the retriever, index in different retriever may be different.
	Index *string
	// SubIndex is the sub index for the retriever, sub index in different retriever may be different.
	SubIndex *string
	// TopK is the top k for the retriever, which means the top number of documents to retrieve.
	TopK *int
	// ScoreThreshold is the score threshold for the retriever, eg 0.5 means the score of the document must be greater than 0.5.
	ScoreThreshold *float64
	// Embedding is the embedder for the retriever, which is used to embed the query for retrieval	.
	Embedding embedding.Embedder

	// DSLInfo carries backend-specific filter/query expressions. The structure and
	// semantics are defined by the underlying store implementation.
	DSLInfo map[string]any
}
```

**File:** components/retriever/option.go (L121-146)
```go
// WrapImplSpecificOptFn wraps an implementation-specific option function so it
// can be passed alongside standard options. For use by Retriever implementors.
func WrapImplSpecificOptFn[T any](optFn func(*T)) Option {
	return Option{
		implSpecificOptFn: optFn,
	}
}

// GetImplSpecificOptions extracts implementation-specific options from opts,
// merging onto base. Call alongside [GetCommonOptions] inside Retrieve.
func GetImplSpecificOptions[T any](base *T, opts ...Option) *T {
	if base == nil {
		base = new(T)
	}

	for i := range opts {
		opt := opts[i]
		if opt.implSpecificOptFn != nil {
			optFn, ok := opt.implSpecificOptFn.(func(*T))
			if ok {
				optFn(base)
			}
		}
	}

	return base
```

**File:** compose/component_to_graph_node.go (L49-91)
```go
func toEmbeddingNode(node embedding.Embedder, opts ...GraphAddNodeOpt) (*graphNode, *graphAddNodeOpts) {
	return toComponentNode(
		node,
		components.ComponentOfEmbedding,
		node.EmbedStrings,
		nil,
		nil,
		nil,
		opts...)
}

func toRetrieverNode(node retriever.Retriever, opts ...GraphAddNodeOpt) (*graphNode, *graphAddNodeOpts) {
	return toComponentNode(
		node,
		components.ComponentOfRetriever,
		node.Retrieve,
		nil,
		nil,
		nil,
		opts...)
}

func toLoaderNode(node document.Loader, opts ...GraphAddNodeOpt) (*graphNode, *graphAddNodeOpts) {
	return toComponentNode(
		node,
		components.ComponentOfLoader,
		node.Load,
		nil,
		nil,
		nil,
		opts...)
}

func toIndexerNode(node indexer.Indexer, opts ...GraphAddNodeOpt) (*graphNode, *graphAddNodeOpts) {
	return toComponentNode(
		node,
		components.ComponentOfIndexer,
		node.Store,
		nil,
		nil,
		nil,
		opts...)
}
```

**File:** flow/retriever/multiquery/multi_query.go (L129-151)
```go
// Config is the config for multi-query retriever.
type Config struct {
	// Rewrite
	// 1. set the following fields to use llm to generate multi queries
	// 	a. chat model, required
	RewriteLLM model.ChatModel
	//	b. prompt llm to generate multi queries, we provide default template so you can leave this field blank
	RewriteTemplate prompt.ChatTemplate
	//	c. origin query variable of your custom template, it can be empty if you use default template
	QueryVar string
	//	d. parser llm output to queries, split content using "\n" by default
	LLMOutputParser func(context.Context, *schema.Message) ([]string, error)
	// 2. set RewriteHandler to provide custom query generation logic, possibly without a ChatModel. If this field is set, it takes precedence over other configurations above
	RewriteHandler func(ctx context.Context, query string) ([]string, error)
	// limit max queries num that Rewrite generates, and excess queries will be truncated, 5 by default
	MaxQueriesNum int

	// Origin Retriever
	OrigRetriever retriever.Retriever

	// fusion docs recalled from multi retrievers, remove dup based on document id by default
	FusionFunc func(ctx context.Context, docs [][]*schema.Document) ([]*schema.Document, error)
}
```

**File:** flow/retriever/router/router.go (L67-103)
```go
// NewRetriever creates a router retriever.
// router retriever is useful when you want to retrieve documents from multiple retrievers with different queries.
// eg.
//
//	routerRetriever := router.NewRetriever(ctx, &router.Config{})
//	docs, err := routerRetriever.Retrieve(ctx, "how to build agent with eino")
//	if err != nil {
//		...
//	}
//	println(docs)
func NewRetriever(ctx context.Context, config *Config) (retriever.Retriever, error) {
	if len(config.Retrievers) == 0 {
		return nil, fmt.Errorf("retrievers is empty")
	}

	router := config.Router
	if router == nil {
		var retrieverSet []string
		for k := range config.Retrievers {
			retrieverSet = append(retrieverSet, k)
		}
		router = func(ctx context.Context, query string) ([]string, error) {
			return retrieverSet, nil
		}
	}

	fusion := config.FusionFunc
	if fusion == nil {
		fusion = rrf
	}

	return &routerRetriever{
		retrievers: config.Retrievers,
		router:     config.Router,
		fusionFunc: fusion,
	}, nil
}
```

**File:** flow/retriever/utils/utils.go (L43-72)
```go
// ConcurrentRetrieveWithCallback concurrently retrieves documents with callback.
func ConcurrentRetrieveWithCallback(ctx context.Context, tasks []*RetrieveTask) {
	wg := sync.WaitGroup{}
	for i := range tasks {
		wg.Add(1)
		go func(ctx context.Context, t *RetrieveTask) {
			ctx = ctxWithRetrieverRunInfo(ctx, t.Retriever)

			defer func() {
				if e := recover(); e != nil {
					t.Err = fmt.Errorf("retrieve panic, query: %s, error: %v", t.Query, e)
					ctx = callbacks.OnError(ctx, t.Err)
				}
				wg.Done()
			}()

			ctx = callbacks.OnStart(ctx, t.Query)
			docs, err := t.Retriever.Retrieve(ctx, t.Query, t.RetrieveOptions...)
			if err != nil {
				callbacks.OnError(ctx, err)
				t.Err = err
				return
			}

			callbacks.OnEnd(ctx, docs)
			t.Result = docs
		}(ctx, tasks[i])
	}
	wg.Wait()
}
```

**File:** compose/graph.go (L296-340)
```go
// AddEmbeddingNode adds a node that implements embedding.Embedder.
// e.g.
//
//	embeddingNode, err := openai.NewEmbedder(ctx, &openai.EmbeddingConfig{
//		Model: "text-embedding-3-small",
//	})
//
//	graph.AddEmbeddingNode("embedding_node_key", embeddingNode)
func (g *graph) AddEmbeddingNode(key string, node embedding.Embedder, opts ...GraphAddNodeOpt) error {
	gNode, options := toEmbeddingNode(node, opts...)
	return g.addNode(key, gNode, options)
}

// AddRetrieverNode adds a node that implements retriever.Retriever.
// e.g.
//
//	retriever, err := vikingdb.NewRetriever(ctx, &vikingdb.RetrieverConfig{})
//
//	graph.AddRetrieverNode("retriever_node_key", retrieverNode)
func (g *graph) AddRetrieverNode(key string, node retriever.Retriever, opts ...GraphAddNodeOpt) error {
	gNode, options := toRetrieverNode(node, opts...)
	return g.addNode(key, gNode, options)
}

// AddLoaderNode adds a node that implements document.Loader.
// e.g.
//
//	loader, err := file.NewLoader(ctx, &file.LoaderConfig{})
//
//	graph.AddLoaderNode("loader_node_key", loader)
func (g *graph) AddLoaderNode(key string, node document.Loader, opts ...GraphAddNodeOpt) error {
	gNode, options := toLoaderNode(node, opts...)
	return g.addNode(key, gNode, options)
}

// AddIndexerNode adds a node that implements indexer.Indexer.
// e.g.
//
//	indexer, err := vikingdb.NewIndexer(ctx, &vikingdb.IndexerConfig{})
//
//	graph.AddIndexerNode("indexer_node_key", indexer)
func (g *graph) AddIndexerNode(key string, node indexer.Indexer, opts ...GraphAddNodeOpt) error {
	gNode, options := toIndexerNode(node, opts...)
	return g.addNode(key, gNode, options)
}
```

**File:** compose/graph_call_options.go (L183-206)
```go
//
//	embeddingOption := compose.WithEmbeddingOption(embedding.WithModel("text-embedding-3-small"))
//	runnable.Invoke(ctx, "input", embeddingOption)
func WithEmbeddingOption(opts ...embedding.Option) Option {
	return withComponentOption(opts...)
}

// WithRetrieverOption is a functional option type for retriever component.
// e.g.
//
//	retrieverOption := compose.WithRetrieverOption(retriever.WithIndex("my_index"))
//	runnable.Invoke(ctx, "input", retrieverOption)
func WithRetrieverOption(opts ...retriever.Option) Option {
	return withComponentOption(opts...)
}

// WithLoaderOption is a functional option type for loader component.
// e.g.
//
//	loaderOption := compose.WithLoaderOption(document.WithCollection("my_collection"))
//	runnable.Invoke(ctx, "input", loaderOption)
func WithLoaderOption(opts ...document.LoaderOption) Option {
	return withComponentOption(opts...)
}
```

**File:** components/types.go (L63-86)
```go
// Component names representing the different categories of components.
type Component string

const (
	// ComponentOfPrompt identifies chat template components.
	ComponentOfPrompt Component = "ChatTemplate"
	// ComponentOfAgenticPrompt identifies agentic template components.
	ComponentOfAgenticPrompt Component = "AgenticChatTemplate"
	// ComponentOfChatModel identifies chat model components.
	ComponentOfChatModel Component = "ChatModel"
	// ComponentOfAgenticModel identifies agentic model components.
	ComponentOfAgenticModel Component = "AgenticModel"
	// ComponentOfEmbedding identifies embedding components.
	ComponentOfEmbedding Component = "Embedding"
	// ComponentOfIndexer identifies indexer components.
	ComponentOfIndexer Component = "Indexer"
	// ComponentOfRetriever identifies retriever components.
	ComponentOfRetriever Component = "Retriever"
	// ComponentOfLoader identifies loader components.
	ComponentOfLoader Component = "Loader"
	// ComponentOfTransformer identifies document transformer components.
	ComponentOfTransformer Component = "DocumentTransformer"
	// ComponentOfTool identifies tool components.
	ComponentOfTool Component = "Tool"
```

**File:** README.md (L134-138)
```markdown
## Component Ecosystem

Eino defines component abstractions (ChatModel, Tool, Retriever, Embedding, etc.) with official implementations for OpenAI, Claude, Gemini, Ark, Ollama, Elasticsearch, and more.

→ [eino-ext](https://github.com/cloudwego/eino-ext)
```



## miniapp studio

Based on this codebase's established patterns, abstracting vector search products would follow the same template already used for LLM providers (Eino) and generalized external capabilities — not reinvent a new design philosophy. Note up front: **there is no existing vector-search library in `miniapp-studio` today** — the only vector-search touchpoints are Pinecone usages in reference/example docs (`plans/zero/architecture.md`, `plans/zero/spriteguard-main.md`), not production code. What follows is how the codebase's *actual* conventions would shape such a library if built.

## 1. Separate the generalized verbs from the provider SDK

The codebase already distinguishes, for any external integration:

> "The provider-neutral capability contract. The connector interface. The provider-specific adapter. The tenant's connection and credentials." — never assume all providers have identical functionality. [1](#2-0) 

Applied to vector search, the "generalized function or purpose" decomposes into the small, provider-neutral verb set every vector DB actually offers, regardless of backend (Pinecone, pgvector, Qdrant, Elasticsearch, Weaviate):

- **Upsert** (write vectors + metadata, keyed by a caller-supplied ID — the natural idempotency key)
- **Query** (top-k nearest-neighbor search over a vector, optionally with a metadata filter)
- **Delete** (by ID or filter)
- **Describe/Stats** (dimension, metric, count — read-only introspection)

Notably, this split already shows up empirically in the codebase's own Pinecone references: *"the connector forwards data operations only — index creation is 403, done once externally"* and the companion caveat that *"document-schema indexes refuse vector writes, so vectors target a plain index."* [2](#2-1) [3](#2-2) 

This is the control-plane/data-plane split you'd bake into the library's scope on day one: **index/collection creation, dimension, and distance-metric configuration are management-plane, done out-of-band**; the Go library owns only the **data-plane verbs** (upsert/query/delete/describe) — mirroring how connectors in this codebase are deliberately restricted to a least-privilege operation subset rather than mirroring a provider's full API surface. [4](#2-3) 

## 2. Use the `Capability[Request,Response]` contract already specified for exactly this problem

The codebase has a generic, already-designed (if not yet implemented) interface for "one provider adapter, many interchangeable backends," with the engine owning lifecycle concerns the business/library code must not reimplement:

```go
type Capability[Request, Response any] interface {
    Call(context.Context, Connection, Request, EffectID) (Response, error)
    Reconcile(context.Context, Connection, Request, EffectID) (Response, Outcome, error)
    Classify(error) Outcome
}

type CapabilityDeclaration struct {
    Name        string
    Limits      Limits
    Idempotency ProviderIdempotency
}
``` [5](#2-4) 

For a vector-search library this maps directly:
- **`Upsert`** declares `ProviderHonorsEffectID` idempotency where the provider's own ID-based overwrite semantics make retries safe (Pinecone upsert-by-ID), or `NoProviderIdempotency` where they don't — the engine/library, not caller code, decides whether a retry after a timeout is safe. [6](#2-5) 
- **`Query`** is a `CapabilityReadOnly` capability — no idempotency declaration needed, safe to retry freely. [7](#2-6) 
- **`Limits`** (`MaxConcurrency`, request rate) is declared per-provider once, not re-specified by every call site — this is exactly the generic "don't reinvent per-operation plumbing" principle the ADR explicitly calls out: *"Retry counts and backoff... Lease durations... Rate/concurrency knobs — these are not business decisions."* [8](#2-7) 

## 3. Confine the provider SDKs behind one package, exactly like the Eino boundary

The codebase has a proven, enforced template for "many interchangeable backend SDKs behind one stable interface": the `ChatModel` provider catalog in `runtime/agent/providers.go`.

```go
type Provider struct {
    Name string
    BaseURLDefault string
    ModelDefault string
    build func(ctx context.Context, key, model, baseURL string, timeout time.Duration) (Model, error)
}
var Providers = []Provider{ {Name: "openai", ..., build: func(...) (Model, error) { return einoopenai.NewChatModel(ctx, cfg) }}, ... }
``` [9](#2-8) 

And the common interface is a type alias so the rest of the codebase never names the vendor SDK type:

```go
type Model = einomodel.ToolCallingChatModel
``` [10](#2-9) 

A vector-search library would do the identical thing: one `VectorStore` interface (`Upsert`, `Query`, `Delete`, `Describe`), a `Provider` catalog (`pinecone`, `pgvector`, `qdrant`, `elasticsearch`, ...) each with a `build` func wrapping the vendor SDK, and a single package that imports those vendor SDKs — enforced the same way Eino is confined, via a compile-time import-boundary test (`go list -f ... ./...` asserting no package outside the vector-store package imports a provider SDK). [11](#2-10) 

That boundary is additionally formalized at the policy layer — provider SDK import paths get registered in the project's dependency allowlist as opt-in, non-core: [12](#2-11) 

## 4. Gate access the same way tools are gated today

Any vector-search capability exposed to an agent (e.g., as a RAG tool) would go through the same `Descriptor`-based role/effect-class check already used for every agent tool call — `Query` would be `EffectReadOnlyExternal`, `Upsert`/`Delete` would need `EffectDurableUncertain` treatment (since embedding/ingest side effects shouldn't be silently retried past the provider's idempotency window):

```go
switch d.Effect {
case connector.EffectPureLocal, connector.EffectBoundedSync,
    connector.EffectReadOnlyExternal, connector.EffectDurableUncertain:
    return d, nil
default:
    return zero, fmt.Errorf("agent: denied: tool %q effect class %q not routable", name, d.Effect)
}
``` [13](#2-12) 

## 5. Why not model it after Eino's own `Retriever`/`Embedding` abstractions

Eino itself already ships generic `Retriever` and `Embedding` component interfaces with `eino-ext` implementations for Elasticsearch and others. The codebase's governance pattern (ADR-0024, ADR-0003) is explicit that *any* adopted framework abstraction gets re-wrapped behind a Studio-owned boundary rather than exposed directly — so even if you used Eino's `Retriever` type under the hood, the library would still wrap it the same way `Model` wraps `einomodel.ToolCallingChatModel`, keeping the vendor abstraction an implementation detail rather than a leaked dependency. [14](#2-13) 

### Summary of the generalized shape

| Vector-search concern | Generalized abstraction in this codebase's idiom |
|---|---|
| Common operations | `Upsert`/`Query`/`Delete`/`Describe` as `Capability[Request,Response]` |
| Idempotency differences per vendor | `ProviderIdempotency{Mode, Scope, Retention}` declared once per capability |
| Rate/concurrency differences | `Limits{MaxConcurrency, Requests, Per}` declared once, not per call |
| Index/collection management vs data ops | Control-plane (create/delete index) kept out-of-band; only data-plane verbs are library capabilities |
| Multiple backends, one interface | `Provider` catalog + `build func(...) (VectorStore, error)`, mirroring `providers.go` |
| Keeping vendor SDKs out of core | Single confining package + boundary test, mirroring `eino_boundary_test.go` / `policy/boundary.go` |
| Authorization before a call reaches a backend | `Descriptor`-based role + effect-class gate, mirroring `gateTool` |

### Citations

**File:** plans/zero/roadmap7.md (L732-746)
```markdown
### 3.5 Connector

A Connector is the replaceable integration boundary to an external provider or system.

It handles provider-specific authentication, transport, API semantics, rate limits, pagination, webhooks, errors, and capability differences.

Distinguish:

- The provider-neutral capability contract.
- The connector interface.
- The provider-specific adapter.
- The tenant's connection and credentials.
- The actual availability and restrictions of the provider.

A connector must explicitly describe unsupported or restricted capabilities. Never assume that all providers have identical functionality.
```

**File:** plans/zero/architecture.md (L796-796)
```markdown
**Pinecone** — duplicate detection: embeds issues into a `doorman-issues` index so triage can flag "already reported." The connector forwards data operations only — index creation is 403, done once externally doorman:30-31 doorman:71-71 .
```

**File:** plans/zero/spriteguard-main.md (L73-78)
```markdown
fallbacks log `mock` and never fake a live call. Box paths are proven
live from a Sprite (GET `/2.0/folders/0/items` → 200, folder create →
201, multipart `/upload/files/content` → 201); Pinecone vector paths
are implemented with a documented-index caveat (document-schema
indexes refuse vector writes, so vectors target a plain index); the
gateway 401s every non-Sprite caller, so connector verification is
```

**File:** plans/zero/interface_consolidated_v2.md (L601-645)
```markdown
    Call(
        context.Context,
        Connection, // opaque tenant-bound connection supplied by engine
        Request,
        EffectID,
    ) (Response, error)

    Reconcile(
        context.Context,
        Connection,
        Request,
        EffectID,
    ) (Response, Outcome, error)

    Classify(error) Outcome
}

type CapabilityDeclaration struct {
    Name        string
    Limits      Limits
    Idempotency ProviderIdempotency
}

type IdempotencyMode uint8

const (
    IdempotencyUnspecified IdempotencyMode = iota // admission rejects this value
    NoProviderIdempotency
    ProviderHonorsEffectID
)

type ProviderIdempotency struct {
    Mode      IdempotencyMode
    Scope     string        // e.g. account, tenant, endpoint; documented by adapter
    Retention time.Duration // provider's actual dedupe retention, if bounded
}

type Outcome uint8 // Applied, NotApplied, or Unknown; engine/adapter protocol only

type Limits struct {
    MaxConcurrency int
    Requests       int
    Per            time.Duration
}
```
```

**File:** plans/zero/interface_consolidated_v3.md (L1128-1140)
```markdown
type CapabilityKind uint8
const (
    CapabilityKindUnspecified CapabilityKind = iota
    CapabilityReadOnly
    CapabilityMutatingEffect
}

type Capability[Request, Response any] interface {
    CapabilityRef
    Call(context.Context, Connection, Request, EffectID) (Response, error)
    Reconcile(context.Context, Connection, Request, EffectID) (Response, Outcome, error)
    Classify(error) Outcome
}
```

**File:** plans/zero/interface_consolidated_v3.md (L1192-1222)
```markdown
### 11.1 Capability declaration and idempotency

The provider-retention declaration MUST distinguish a finite retention window from a provider guarantee that the key never expires; zero duration MUST NOT ambiguously mean both:

```go
type RetentionKind uint8
const (
    RetentionUnspecified RetentionKind = iota // admission rejects for ProviderHonorsEffectID
    RetentionFinite
    RetentionNeverExpires
    RetentionNotApplicable // required with NoProviderIdempotency or ReadOnly
)

type IdempotencyRetention struct {
    Kind   RetentionKind
    Window time.Duration // positive only for RetentionFinite
}
```

`NoProviderIdempotency` uses a not-applicable retention declaration. `ProviderHonorsEffectID` requires a non-empty key scope and either a positive finite window or an explicit, evidence-backed `RetentionNeverExpires` declaration. `CapabilityReadOnly` requires `IdempotencyNotApplicable` plus `RetentionNotApplicable` and MUST expose only the side-effect-free Read interface. `CapabilityMutatingEffect` MUST use `ProviderHonorsEffectID` or `NoProviderIdempotency`; `IdempotencyNotApplicable` is invalid for it.

Every capability MUST declare:

- Stable capability name, kind, and request/response schema identities.
- For `CapabilityReadOnly`: a side-effect-free `Read` contract, safe repeat semantics, and `IdempotencyNotApplicable`/`RetentionNotApplicable`.
- For `CapabilityMutatingEffect`: `Call`, `Reconcile`, and `Classify` behavior; either `ProviderHonorsEffectID` or `NoProviderIdempotency`; and, if the provider honors EffectID, its key scope and retention semantics. `IdempotencyUnspecified` is rejected.
- Any known provider concurrency/rate limits. Unknown bounds are explicit, not silently treated as unlimited.

If retention is finite, the engine tracks the window conservatively from the earliest possible provider acceptance: no later than the first outbound attempt's start time, not the time the client receives a response or records it locally. Once that conservative window may have elapsed, the engine MUST reconcile through independent evidence or hold; it MUST NOT assume the provider still remembers the key. An adapter may use an earlier anchor if required by the provider's documented semantics, but never a later one without evidence.

`NoProviderIdempotency` does not authorize blind retry. Repeated calls are permitted only after a definitive NotApplied outcome or evidence that establishes safety.
```

**File:** plans/zero/interface_consolidated.md (L307-326)
```markdown
## **4. What I would remove from both proposals**

To maximize the engine, I would deliberately remove the following from the business-facing API:

| Remove from application API              | Engine responsibility              |
| ---------------------------------------- | ---------------------------------- |
| Retry counts and backoff                 | Class-specific execution policy    |
| Lease durations and renewals             | Ownership and fencing              |
| Worker configuration                     | River and execution runtime        |
| Database connection and pool settings    | Runtime configuration              |
| Workflow journal and checkpoint tables   | PostgreSQL-native execution engine |
| Cursor persistence                       | Batch engine                       |
| Effect journal and reconciliation states | K5–K8                              |
| Signal and timer persistence             | Class D runtime                    |
| Tenant and principal setters             | Trusted identity and authorization |
| Telemetry setup and shutdown             | `observe` and lifecycle            |
| Migrations bootstrap plumbing            | Runtime and release tooling        |
| Conformance test implementation          | `evalkit`                          |

These are not business decisions. They should be configurable through deployment or engine policy where necessary, not through every operation's declaration.
```

**File:** runtime/agent/providers.go (L1-56)
```go
package agent

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	einoclaude "github.com/cloudwego/eino-ext/components/model/claude"
	einogemini "github.com/cloudwego/eino-ext/components/model/gemini"
	einoopenai "github.com/cloudwego/eino-ext/components/model/openai"
	"google.golang.org/genai"
)

// Provider names for MODEL_PROVIDER. The default is ProviderOpenAI.
const (
	ProviderOpenAI     = "openai"
	ProviderAnthropic  = "anthropic"
	ProviderGoogle     = "google"
	ProviderOpenRouter = "openrouter"
	ProviderMeta       = "meta"
	ProviderSubQ       = "subq"
)

// EnvModelProvider selects the live model provider.
const EnvModelProvider = "MODEL_PROVIDER"

// DefaultProvider is used when MODEL_PROVIDER is unset.
const DefaultProvider = ProviderOpenAI

// Provider describes one live model backend: its sane defaults and how
// to build it. Defaults are best-effort and always overridable via
// MODEL_MODEL / MODEL_BASE_URL.
type Provider struct {
	Name string
	// BaseURLDefault is the OpenAI-compatible endpoint override ("" =
	// the adapter's own default, e.g. api.openai.com).
	BaseURLDefault string
	// ModelDefault is the cost-conscious default model id.
	ModelDefault string
	// build constructs the tool-calling model. baseURL may be "".
	build func(ctx context.Context, key, model, baseURL string, timeout time.Duration) (Model, error)
}

// Providers is the supported live-model catalog, in prompt order.
var Providers = []Provider{
	{
		Name: "openai", BaseURLDefault: "", ModelDefault: "gpt-4o-mini",
		build: func(ctx context.Context, key, model, baseURL string, timeout time.Duration) (Model, error) {
			cfg := &einoopenai.ChatModelConfig{APIKey: key, Model: model, Timeout: timeout}
			if baseURL != "" {
				cfg.BaseURL = baseURL
			}
			return einoopenai.NewChatModel(ctx, cfg)
		},
```

**File:** runtime/agent/model.go (L16-19)
```go
// Model is the chat-model contract the engine drives. It aliases the
// Eino tool-calling model so executors can name the type without
// importing Eino (eino stays confined to this package).
type Model = einomodel.ToolCallingChatModel
```

**File:** runtime/agent/eino_boundary_test.go (L11-46)
```go
// Eino stays an engine-internal detail: only this package may import
// Eino modules anywhere in the runtime module. The cloudwego/eino
// substring covers eino proper and eino-ext/* (shared prefix);
// eino-contrib lives under its own org path and is matched
// separately (F-003).
func TestEinoImportsConfined(t *testing.T) {
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		t.Fatal("caller unavailable")
	}
	modDir := filepath.Dir(filepath.Dir(file))
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain required for the eino-boundary gate")
	}
	for _, field := range []string{"Imports", "TestImports"} {
		cmd := exec.Command(goBin, "list", "-f",
			"{{.ImportPath}} <- {{join ."+field+" \" \"}}", "./...")
		cmd.Dir = modDir
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %s: %v", field, err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			parts := strings.SplitN(line, " <- ", 2)
			if len(parts) != 2 {
				continue
			}
			pkg, imports := parts[0], parts[1]
			if !strings.Contains(imports, "cloudwego/eino") &&
				!strings.Contains(imports, "eino-contrib") {
				continue
			}
			if !strings.HasSuffix(pkg, "/runtime/agent") {
				t.Errorf("eino import outside engine: %s (%s)", pkg, field)
			}
```

**File:** policy/boundary.go (L66-77)
```go
			// ADR-0024: agent framework + model provider integrations
			// stay out of core. The eino prefix also matches
			// eino-ext/* provider paths; eino-contrib lives under
			// its own org and needs its own entry (F-003).
			"github.com/cloudwego/eino",
			"github.com/eino-contrib",
			"github.com/meguminnnnnnnnn/go-openai",
			"github.com/anthropics/",
			"google.golang.org/genai",
			"github.com/deepgram/deepgram-go-sdk",
			"github.com/elevenlabs/elevenlabs-go",
		},
```

**File:** runtime/agent/tools.go (L14-40)
```go
// gateTool resolves a tool name through Layer 2 descriptors and enforces
// the role and effect-class boundary. Unknown names, disallowed roles,
// and non-routable classes fail closed before any execution.
func gateTool(descs map[string]connector.Descriptor, role connector.CapRole, name string) (connector.Descriptor, error) {
	var zero connector.Descriptor
	d, ok := descs[name]
	if !ok {
		return zero, fmt.Errorf("agent: denied: unknown tool %q", name)
	}
	allowed := false
	for _, r := range d.Roles {
		if r == role {
			allowed = true
			break
		}
	}
	if !allowed {
		return zero, fmt.Errorf("agent: denied: role %q may not call %q", role, name)
	}
	switch d.Effect {
	case connector.EffectPureLocal, connector.EffectBoundedSync,
		connector.EffectReadOnlyExternal, connector.EffectDurableUncertain:
		return d, nil
	default:
		return zero, fmt.Errorf("agent: denied: tool %q effect class %q not routable", name, d.Effect)
	}
}
```

**File:** docs/adr/0024-agent-runtime-foundation.md (L31-42)
```markdown
## Decision

1. **Adopt Eino as the agent foundation.** Eino's component seams
   (`ToolCallingChatModel.WithTools`, `InvokableTool`, `StreamReader`,
   `ToolsNodeConfig` with unknown-tool handler, Runner) map directly onto
   a Studio-owned boundary with minimal wrapping, and the mechanics are
   proven in our harness. ADK is rejected for v0.2.10: its Runner bundles
   session/artifact/memory services that overlap Studio's durability
   ownership, and its `cloud.google.com/go/*` dependency graph is heavier
   than Eino's core. ADK's advantages (stable v2 line, Google backing,
   built-in confirmation predicates) are recorded; Eino's 0.x velocity is
   contained by pinning plus the replaceable boundary.
```



## engrams

The `engrams` codebase does not contain any vector search functionality, embeddings, or a Go library at all — the repo is a Rust/TypeScript system (the `engram-coordinator` crate in Rust, plus a Bun/TypeScript orchestrator), and nothing in it deals with vector databases, embeddings, or semantic/vector search of any kind.

What I did find is a conceptually related pattern worth looking at: `engrams` already builds a provider-agnostic abstraction for a different domain — git hosting — via the `GitForge` trait in `engram-core`, documented in `docs/adr/0023-engrams-on-engrams-dogfooding.md`. It generalizes GitHub/GitLab/Gitea/Bitbucket into two provider-agnostic operations (`mint_repo_token`, `create_pull_request`) with neutral types that are verified to map onto each provider's actual API shape. [1](#1-0) 

Similarly, there's `Integration` / `MintKindDescriptor` in `engram-core::traits`, used by `crates/engram-coordinator/src/providers/integrations.rs` to register and lazily resolve provider-specific credential-minting engines behind one uniform interface, keyed by provider name. [2](#1-1) [3](#1-2) 

These are useful *design patterns* to borrow (trait-based neutral operation set + per-provider adapter + lazy/cached resolution + explicit mapping-correctness verification across providers), but none of this is vector-search-specific, and there is no Go code in this repository to extend. If you want, I can describe in general terms how one would design such a Go library (e.g. an interface like `VectorStore` with `Upsert`/`Query`/`Delete`/`CreateIndex` generalized over filtering, hybrid search, namespaces, and metadata, with per-backend adapters), but that would be independent of anything present in `engrams`.

Given this is a request for a new, unrelated Go library rather than a question about or change to the `engrams` codebase, I won't produce a plan tied to this repo — there's no existing code here to extend for this purpose.

### Citations

**File:** docs/adr/0023-engrams-on-engrams-dogfooding.md (L82-98)
```markdown
### 2. `GitForge` — a provider-agnostic git authority (mint + change-request)

A `GitForge` trait in `engram-core` (mirroring `SecretStore` / `BlobStorage`) is a
**platform-side authority** with two provider-agnostic operations:

- `mint_repo_token(repo) -> ScopedToken` — a short-lived, repo-scoped credential.
- `create_pull_request(repo, spec) -> PullRequest` — open a **change request**, neutral over
  GitHub Pull Requests, GitLab Merge Requests, Gitea/Bitbucket PRs. Neutral types
  (`head_branch`/`base_branch`/`title`/`body`/`draft` → `url`/`id`/`state`) verified to map
  onto both GitHub (`head`/`base`/`body`/`html_url`/`number`) and GitLab
  (`source_branch`/`target_branch`/`description`/`web_url`/`iid`).

The **agent drives the work** — it runs `git push`, decides when to open a change request, and
supplies the title/branches — but invokes engrams' uniform op rather than shelling out to a
provider-specific `gh`/`glab`. The abstraction (not the agent) owns provider differences, and
the platform captures the resulting URL. GitHub ships first (`engram-git-github`, a GitHub
App: RS256 JWT → installation token); GitLab/Gitea are the agnosticism payoff, deferred.
```

**File:** crates/engram-coordinator/src/providers/integrations.rs (L1-13)
```rust
//! ADR 0056/0057: the coordinator's registry of provider [`Integration`]s.
//!
//! Subsumes the single `state.forge: Option<Arc<dyn GitForge>>`. Keyed by
//! `Integration::provider()`, so the forge seam looks up `"github"` and a future
//! provider registers alongside it without new platform plumbing.
//!
//! ADR 0057 C2: mint engines are no longer built eagerly from coordinator boot
//! env. The broker carries a **mint-kind registry** (data-driven descriptors,
//! one per built-in mint crate) and builds engines **lazily** from the composed
//! [`SecretStore`] (org-secret store → deployment → boot-env fallback) on first
//! use, caching them under a `version` that an org-secret rotation bumps
//! ([`IntegrationBroker::invalidate`]). The eager path stays for tests + any
//! explicitly-registered integration.
```

**File:** crates/engram-coordinator/src/providers/integrations.rs (L188-202)
```rust
    pub async fn resolve(
        &self,
        provider: &str,
        secrets: &Arc<dyn SecretStore>,
    ) -> Option<Arc<dyn Integration>> {
        if let Some(e) = self.eager.get(provider) {
            return Some(e.clone());
        }
        let desc = self.by_provider.get(provider)?;
        let version = self.version.load(Ordering::Acquire);
        if let Some((v, eng)) = self.lazy.lock().get(provider) {
            if *v == version {
                return Some(eng.clone());
            }
        }
```




## goclaw

GoClaw already contains most of the building blocks for a general-purpose vector-search library — they're just scattered across ~15 `internal/store/pg/*.go` files and duplicated per domain (memory, vault, skills, knowledge graph, team tasks, episodic summaries, agents). Extracting them into a standalone library means separating the **generic vector-search lifecycle** from the **PostgreSQL/pgvector-specific plumbing** that currently implements it.

## What GoClaw already generalizes well (reuse as-is)

**1. The embedding abstraction is already backend-agnostic.** `EmbeddingProvider` is a 3-method interface (`Name()`, `Model()`, `Embed(ctx, texts) ([][]float32, error)`) [1](#3-0) , implemented once for OpenAI-compatible APIs and reused via embedding/wrapping for Voyage AI, which just points the same client at a different base URL [2](#3-1) . This is exactly the right shape for a library: one `Embedder` interface, N provider adapters.

**2. Chunking is already decoupled from storage.** `ChunkText(text, maxChunkLen, overlap)` splits on paragraph boundaries with configurable overlap and returns `TextChunk{Text, StartLine, EndLine}`, with no DB dependency at all [3](#3-2) . This is directly liftable.

**3. Retry/robustness around embedding calls is generic.** Batch-size capping (2048 texts/batch), dimension validation against an expected size, index-reordering of out-of-order API responses, and shared HTTP retry logic (`providers.RetryDo`) all belong in a library layer, not a PG file [4](#3-3) .

## What's hardwired to Postgres/pgvector and needs to become a pluggable interface

Right now, every domain (`memory_search.go`, `vault_documents.go`, `knowledge_graph.go`, `teams_tasks.go`, `episodic_summaries.go`, `skills_embedding.go`) **reimplements the same four operations** against raw SQL:

- Vector similarity query using the `<=>` cosine-distance operator and a `vectorToString()` serialization helper to format `[]float32` as a pgvector literal [5](#3-4) [6](#3-5) .
- FTS query using `tsvector`/`plainto_tsquery`, run in parallel with the vector query.
- A **hybrid merge** function combining FTS + vector scores with configurable weights, per-user/per-scope boosts, and normalization — reimplemented nearly identically in `hybridMerge` (memory) [7](#3-6) , `mergeResults` (vault) [8](#3-7) , `hybridMergeEntities` (knowledge graph) [9](#3-8) , and task search [10](#3-9) .
- Graceful degradation to FTS-only when no embedding provider is configured or embedding fails [11](#3-10) .

This is the generalized shape of "vector search" the library should express as **interfaces, not SQL**:

```go
type VectorStore interface {
    Upsert(ctx context.Context, id string, vec []float32, meta map[string]any) error
    Query(ctx context.Context, vec []float32, k int, filter Filter) ([]ScoredItem, error)
    Delete(ctx context.Context, id string) error
}

type HybridSearcher struct {
    Vectors  VectorStore
    Keyword  KeywordStore   // optional FTS/BM25 backend
    Embedder Embedder
    Weights  HybridWeights  // text/vector weight, boosts
}

func (h *HybridSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]ScoredItem, error)
```

Each vendor (pgvector, Pinecone, Qdrant, Weaviate, Milvus, an in-memory brute-force backend for tests) implements `VectorStore`, while `HybridSearcher.Search` contains the **one** copy of the embed→query→merge→normalize→filter pipeline that's currently duplicated six times. `vectorToString`/`parseVector` become a pgvector-specific adapter detail hidden behind the interface, not something every call site has to know about [12](#3-11) .

## Other GoClaw-proven generalized operations worth carrying into the library

- **Embedding cache keyed by content hash**: `embedding_cache` table looked up by `(hash, provider, model)` before re-embedding unchanged content, with graceful dimension-mismatch handling [13](#3-12) . This is a classic "avoid re-embedding unchanged content" pattern any vector-search library should offer as a decorator around `Embedder`.
- **Backfill/reindex workflow**: `BackfillEmbeddings` paginates through rows missing embeddings in fixed batches, safe to re-run [14](#3-13)  — generalize as a `Reindexer` that walks any `Source` of (id, text, hash) tuples.
- **Dimension contract enforcement**: a single `ExpectedEmbeddingDim` constant checked at embed time [15](#3-14)  — generalize to a dimension check at `VectorStore` construction time so swapping embedding models/vector backends fails fast instead of corrupting an index.
- **Scoped/filtered search** (tenant, team, per-user vs. global, per-agent): currently baked into raw SQL `WHERE` clause builders (`scopeClause`, `vaultSearchScope`) [16](#3-15)  — this generalizes as the `Filter` parameter on `VectorStore.Query`, something every vector DB SDK (Pinecone, Qdrant, Weaviate) already supports as metadata filters, so it maps cleanly.
- **Mock/deterministic embedder for tests**: `mockEmbedProvider` hashes text into a deterministic vector [17](#3-16)  — a reusable testing utility for the library.

## Summary

GoClaw's current vector-search code is a correct but **non-DRY** reference implementation: the *operations* (embed, chunk, cache, upsert, similarity query, hybrid merge, backfill, scoped filtering) are the right generalized vocabulary for a library, but they're implemented once per domain table against raw pgvector SQL instead of once behind a `VectorStore`/`Embedder`/`HybridSearcher` interface set. Building the library means: (1) keep `Embedder` and `ChunkText` nearly as-is, (2) extract the `hybridMerge`/`mergeResults`/`hybridMergeEntities` duplication into one generic weighted-merge function parameterized by score type, (3) replace direct SQL (`vectorToString`, `<=>` operator, `scopeClause`) with a `VectorStore` interface that pgvector becomes one implementation of among several, and (4) lift the embedding-cache and backfill patterns as generic decorators/utilities rather than table-specific functions.

### Citations

**File:** internal/memory/embeddings.go (L35-128)
```go
func ChunkText(text string, maxChunkLen, overlap int) []TextChunk {
	if maxChunkLen <= 0 {
		maxChunkLen = 1000
	}
	if overlap < 0 {
		overlap = 0
	}
	// Clamp overlap to half the chunk size to prevent infinite loop
	if overlap >= maxChunkLen/2 {
		overlap = maxChunkLen / 2
	}

	lines := strings.Split(text, "\n")
	var chunks []TextChunk
	var current strings.Builder
	startLine := 1

	// overlapLines holds trailing lines from the previous chunk to prepend to the next.
	var overlapLines []string
	overlapStartLine := 0

	flush := func(endLine int) {
		content := strings.TrimSpace(current.String())
		if content != "" {
			chunks = append(chunks, TextChunk{
				Text:      content,
				StartLine: startLine,
				EndLine:   endLine,
			})
		}

		// Compute overlap lines to carry into the next chunk.
		overlapLines = nil
		overlapStartLine = 0
		if overlap > 0 && endLine > 0 {
			charCount := 0
			for j := endLine - 1; j >= startLine-1 && j >= 0; j-- {
				lineLen := len(lines[j])
				if charCount+lineLen > overlap {
					break
				}
				charCount += lineLen + 1 // +1 for newline
				overlapLines = append(overlapLines, lines[j])
				overlapStartLine = j + 1 // 1-based
			}
			// Reverse to restore original order
			for left, right := 0, len(overlapLines)-1; left < right; left, right = left+1, right-1 {
				overlapLines[left], overlapLines[right] = overlapLines[right], overlapLines[left]
			}
		}

		current.Reset()
		// Seed next chunk with overlap content
		if len(overlapLines) > 0 {
			startLine = overlapStartLine
			for k, ol := range overlapLines {
				if k > 0 {
					current.WriteString("\n")
				}
				current.WriteString(ol)
			}
		} else {
			startLine = endLine + 1
		}
	}

	for i, line := range lines {
		lineNum := i + 1

		// Paragraph boundary: empty line
		if strings.TrimSpace(line) == "" && current.Len() > 0 {
			if current.Len() >= maxChunkLen/2 {
				flush(lineNum - 1)
				continue
			}
		}

		if current.Len() > 0 {
			current.WriteString("\n")
		}
		current.WriteString(line)

		// Force flush if too large
		if current.Len() >= maxChunkLen {
			flush(lineNum)
		}
	}

	if current.Len() > 0 {
		flush(len(lines))
	}

	return chunks
}
```

**File:** internal/memory/embeddings.go (L130-140)
```go
// EmbeddingProvider generates vector embeddings for text.
type EmbeddingProvider interface {
	// Name returns the provider identifier (e.g., "openai", "voyage").
	Name() string

	// Model returns the model used for embeddings.
	Model() string

	// Embed generates embeddings for a batch of texts.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}
```

**File:** internal/providers/embedding_voyage.go (L1-19)
```go
package providers

// VoyageEmbeddingProvider wraps OpenAIEmbeddingProvider with Voyage AI base URL.
// Voyage is Anthropic's embedding partner and uses the same wire format as OpenAI.
type VoyageEmbeddingProvider struct {
	*OpenAIEmbeddingProvider
}

// NewVoyageEmbeddingProvider creates an embedding provider for Voyage AI.
// Default model: voyage-3 (1024 dim) — NOTE: must use voyage-3-large (1536 dim)
// or text-embedding-3-small via OpenAI to match the system's pgvector(1536) column.
func NewVoyageEmbeddingProvider(apiKey, model string) *VoyageEmbeddingProvider {
	if model == "" {
		model = "voyage-3-large" // 1536 dimensions, matches pgvector column
	}
	p := NewOpenAIEmbeddingProvider(apiKey, "https://api.voyageai.com/v1", model)
	p.providerName = "voyage"
	return &VoyageEmbeddingProvider{OpenAIEmbeddingProvider: p}
}
```

**File:** internal/providers/embedding_openai.go (L15-17)
```go
// ExpectedEmbeddingDim is the pgvector column dimension used across the system.
// All embedding providers must return vectors of this dimension.
const ExpectedEmbeddingDim = 1536
```

**File:** internal/providers/embedding_openai.go (L59-145)
```go
// Embed generates vector embeddings for the given texts.
// Returns [][]float32 where each inner slice has ExpectedEmbeddingDim elements.
func (p *OpenAIEmbeddingProvider) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	results := make([][]float32, len(texts))

	// Process in batches of embeddingBatchSize
	for start := 0; start < len(texts); start += embeddingBatchSize {
		end := min(start+embeddingBatchSize, len(texts))

		embeddings, err := p.embedBatch(ctx, texts[start:end])
		if err != nil {
			return nil, fmt.Errorf("embedding batch [%d:%d]: %w", start, end, err)
		}

		for i, emb := range embeddings {
			results[start+i] = emb
		}
	}

	return results, nil
}

func (p *OpenAIEmbeddingProvider) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	reqBody := map[string]any{
		"model": p.model,
		"input": texts,
	}

	return RetryDo(ctx, p.retry, func() ([][]float32, error) {
		data, err := json.Marshal(reqBody)
		if err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, "POST", p.apiBase+"/embeddings", bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+p.apiKey)

		resp, err := p.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("embedding request: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return nil, &HTTPError{
				Status:     resp.StatusCode,
				Body:       string(body),
				RetryAfter: ParseRetryAfter(resp.Header.Get("Retry-After")),
			}
		}

		var result embeddingResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, fmt.Errorf("decode embedding response: %w", err)
		}

		// Convert float64 → float32, validate dimension, sort by index
		embeddings := make([][]float32, len(texts))
		for _, d := range result.Data {
			if d.Index >= len(embeddings) {
				continue
			}
			if len(d.Embedding) != ExpectedEmbeddingDim {
				return nil, fmt.Errorf(
					"embedding dimension mismatch: model %s returned %d, expected %d (pgvector column)",
					p.model, len(d.Embedding), ExpectedEmbeddingDim,
				)
			}
			vec := make([]float32, len(d.Embedding))
			for j, v := range d.Embedding {
				vec[j] = float32(v)
			}
			embeddings[d.Index] = vec
		}

		return embeddings, nil
	})
}
```

**File:** internal/store/pg/vault_documents.go (L470-478)
```go

	f := vaultSearchScope{
		agentID: aid,
		team:    buildSearchTeamFilter(opts.TeamID, opts.TeamIDs),
		// Chat-scope filter (applies only when team is isolated + chat_id non-nil/non-empty).
		chat:     buildSearchChatFilter(opts.ChatID, opts.TeamIsolated),
		scope:    opts.Scope,
		docTypes: opts.DocTypes,
	}
```

**File:** internal/store/pg/vault_documents.go (L676-701)
```go
// vectorSearch ranks docs by cosine similarity of the header embedding or of
// the closest body chunk, whichever is higher.
func (s *PGVaultStore) vectorSearch(ctx context.Context, embedding []float32, tenantID uuid.UUID, f vaultSearchScope, limit int) ([]store.VaultSearchResult, error) {
	vecStr := vectorToString(embedding)
	docHits, err := selectSearchRows(ctx, `SELECT id, tenant_id, agent_id, team_id, chat_id, scope, custom_scope, path, path_basename, title, doc_type, content_hash, summary, metadata, created_at, updated_at,
			1 - (embedding <=> $1) AS score
		FROM vault_documents
		WHERE tenant_id = $2 AND embedding IS NOT NULL`,
		[]any{vecStr, tenantID}, f, " ORDER BY embedding <=> $1 LIMIT $%d", limit)
	if err != nil {
		return nil, err
	}

	// One doc can own several of the nearest chunks, so fetch extra rows to
	// still end up with enough distinct docs after bestHitPerDoc.
	chunkHits, err := selectSearchRows(ctx, `SELECT `+vaultDocCols+`,
			1 - (c.embedding <=> $1) AS score
		FROM vault_document_chunks c
		JOIN vault_documents d ON d.id = c.document_id
		WHERE c.tenant_id = $2 AND c.embedding IS NOT NULL`,
		[]any{vecStr, tenantID}, f, " ORDER BY c.embedding <=> $1 LIMIT $%d", limit*3)
	if err != nil {
		return nil, err
	}
	return bestHitPerDoc(docHits, chunkHits), nil
}
```

**File:** internal/store/pg/vault_documents.go (L733-786)
```go
// mergeResults combines FTS and vector results with weighted scoring.
func (s *PGVaultStore) mergeResults(fts, vec []store.VaultSearchResult, ftsW, vecW float64, maxResults int) []store.VaultSearchResult {
	seen := make(map[string]*store.VaultSearchResult)

	// Normalize FTS scores
	var maxFTS float64
	for _, r := range fts {
		if r.Score > maxFTS {
			maxFTS = r.Score
		}
	}
	for _, r := range fts {
		norm := r.Score
		if maxFTS > 0 {
			norm = r.Score / maxFTS
		}
		r.Score = norm * ftsW
		seen[r.Document.ID] = &r
	}

	// Normalize vector scores and merge
	var maxVec float64
	for _, r := range vec {
		if r.Score > maxVec {
			maxVec = r.Score
		}
	}
	for _, r := range vec {
		norm := r.Score
		if maxVec > 0 {
			norm = r.Score / maxVec
		}
		if existing, ok := seen[r.Document.ID]; ok {
			existing.Score += norm * vecW
		} else {
			r.Score = norm * vecW
			seen[r.Document.ID] = &r
		}
	}

	// Collect and sort
	results := make([]store.VaultSearchResult, 0, len(seen))
	for _, r := range seen {
		results = append(results, *r)
	}
	// Sort descending by score
	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
	if len(results) > maxResults {
		results = results[:maxResults]
	}
	return results
}
```

**File:** internal/store/pg/knowledge_graph.go (L294-332)
```go
func (s *PGKnowledgeGraphStore) vectorSearchEntities(ctx context.Context, embedding []float32, agentID uuid.UUID, userID string, limit int, shared bool) ([]scoredEntity, error) {
	vecStr := vectorToString(embedding)

	where := "agent_id = $1 AND valid_until IS NULL AND embedding IS NOT NULL"
	args := []any{agentID}
	idx := 2
	if !shared && userID != "" {
		where += fmt.Sprintf(" AND user_id = $%d", idx)
		args = append(args, userID)
		idx++
	}
	tc, tcArgs, _, err := scopeClause(ctx, idx)
	if err != nil {
		return nil, err
	}
	if tc != "" {
		where += tc
		args = append(args, tcArgs...)
		idx++
	}
	args = append(args, vecStr, limit)
	q := fmt.Sprintf(`
		SELECT id, agent_id, user_id, external_id, name, entity_type, description,
		       properties, source_id, confidence, created_at, updated_at,
		       1 - (embedding <=> $%d::vector) AS score
		FROM kg_entities
		WHERE %s
		ORDER BY embedding <=> $%d::vector LIMIT $%d`, idx, where, idx, idx+1)

	var sRows []scoredEntityRow
	if err = pkgSqlxDB.SelectContext(ctx, &sRows, q, args...); err != nil {
		return nil, err
	}
	results := make([]scoredEntity, len(sRows))
	for i := range sRows {
		results[i] = scoredEntity{Entity: sRows[i].toEntity(), Score: sRows[i].Score}
	}
	return results, nil
}
```

**File:** internal/store/pg/knowledge_graph.go (L334-369)
```go
// hybridMergeEntities combines ILIKE and vector results with weighted scoring.
func hybridMergeEntities(ilike, vec []scoredEntity, textWeight, vectorWeight float64) []store.Entity {
	type mergedEntry struct {
		Entity store.Entity
		Score  float64
	}
	seen := make(map[string]*mergedEntry)

	for _, r := range ilike {
		if existing, ok := seen[r.Entity.ID]; ok {
			existing.Score += r.Score * textWeight
		} else {
			seen[r.Entity.ID] = &mergedEntry{Entity: r.Entity, Score: r.Score * textWeight}
		}
	}
	for _, r := range vec {
		if existing, ok := seen[r.Entity.ID]; ok {
			existing.Score += r.Score * vectorWeight
		} else {
			seen[r.Entity.ID] = &mergedEntry{Entity: r.Entity, Score: r.Score * vectorWeight}
		}
	}

	results := make([]store.Entity, 0, len(seen))
	scores := make(map[string]float64, len(seen))
	for id, entry := range seen {
		results = append(results, entry.Entity)
		scores[id] = entry.Score
	}

	slices.SortFunc(results, func(a, b store.Entity) int {
		return cmp.Compare(scores[b.ID], scores[a.ID]) // descending
	})

	return results
}
```

**File:** internal/store/pg/memory_search.go (L211-275)
```go
// hybridMerge combines FTS and vector results with weighted scoring.
// Per-user results get a 1.2x boost. Deduplication: user copy wins over global.
// NOTE: when shared memory is active, the 1.2x personal boost still applies —
// consider removing it in shared mode if all docs should be treated equally.
func hybridMerge(fts, vec []scoredChunk, textWeight, vectorWeight float64, currentUserID string) []store.MemorySearchResult {
	type key struct {
		Path      string
		StartLine int
	}
	seen := make(map[key]*store.MemorySearchResult)

	addResult := func(r scoredChunk, weight float64) {
		k := key{r.Path, r.StartLine}
		scope := "global"
		boost := 1.0
		if r.UserID != nil && *r.UserID != "" {
			scope = "personal"
			boost = 1.2
		}
		score := r.Score * weight * boost

		if existing, ok := seen[k]; ok {
			existing.Score += score
			// User copy wins
			if scope == "personal" {
				existing.Scope = "personal"
				existing.Snippet = r.Text
			}
		} else {
			seen[k] = &store.MemorySearchResult{
				Path:      r.Path,
				StartLine: r.StartLine,
				EndLine:   r.EndLine,
				Score:     score,
				Snippet:   r.Text,
				Source:    "memory",
				Scope:     scope,
			}
		}
	}

	for _, r := range fts {
		addResult(r, textWeight)
	}
	for _, r := range vec {
		addResult(r, vectorWeight)
	}

	// Collect and sort by score
	results := make([]store.MemorySearchResult, 0, len(seen))
	for _, r := range seen {
		results = append(results, *r)
	}

	// Simple sort (descending score)
	for i := 0; i < len(results); i++ {
		for j := i + 1; j < len(results); j++ {
			if results[j].Score > results[i].Score {
				results[i], results[j] = results[j], results[i]
			}
		}
	}

	return results
}
```

**File:** internal/store/pg/teams_tasks.go (L380-401)
```go
	// If no embedding provider, return FTS-only results (graceful degradation).
	if s.embProvider == nil {
		return truncatedFTS()
	}

	// Hybrid search: combine FTS + vector similarity.
	embeddings, err := s.embProvider.Embed(ctx, []string{query})
	if err != nil {
		slog.Warn("task search embedding failed, falling back to FTS", "error", err)
		return truncatedFTS()
	}
	if len(embeddings) == 0 || len(embeddings[0]) == 0 {
		return truncatedFTS()
	}

	vecResults, err := s.SearchTasksByEmbedding(ctx, teamID, embeddings[0], limit*2, userID)
	if err != nil {
		slog.Warn("task vector search failed, falling back to FTS", "error", err)
		return truncatedFTS()
	}

	return hybridMergeTaskResults(ftsResults, vecResults, 0.3, 0.7, limit), nil
```

**File:** internal/store/pg/memory_embedding_cache.go (L18-103)
```go
// lookupEmbeddingCache fetches cached embeddings for the given content hashes.
// Returns a map from hash -> embedding vector. Missing hashes are simply absent.
func (s *PGMemoryStore) lookupEmbeddingCache(ctx context.Context, hashes []string, provider, model string) (map[string][]float32, error) {
	if len(hashes) == 0 {
		return nil, nil
	}

	// Build positional params: $1..$N for hashes, $N+1 for provider, $N+2 for model
	placeholders := make([]string, len(hashes))
	args := make([]any, 0, len(hashes)+2)
	for i, h := range hashes {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args = append(args, h)
	}
	args = append(args, provider, model)

	query := fmt.Sprintf(
		"SELECT hash, embedding FROM embedding_cache WHERE hash IN (%s) AND provider = $%d AND model = $%d",
		strings.Join(placeholders, ","), len(hashes)+1, len(hashes)+2,
	)

	type cacheRow struct {
		Hash      string `db:"hash"`
		Embedding string `db:"embedding"`
	}
	var cacheRows []cacheRow
	if err := pkgSqlxDB.SelectContext(ctx, &cacheRows, query, args...); err != nil {
		return nil, fmt.Errorf("lookup embedding cache: %w", err)
	}

	result := make(map[string][]float32, len(hashes))
	for _, row := range cacheRows {
		vec, err := parseVector(row.Embedding)
		if err != nil {
			slog.Warn("embedding cache parse error", "hash", row.Hash, "error", err)
			continue
		}
		result[row.Hash] = vec
	}
	return result, nil
}

// writeEmbeddingCache batch-upserts embedding cache entries.
// Gracefully skips on dimension mismatch (schema uses vector(1536)).
func (s *PGMemoryStore) writeEmbeddingCache(ctx context.Context, entries []embeddingCacheEntry, provider, model string) error {
	if len(entries) == 0 {
		return nil
	}

	now := time.Now()
	tenantID := tenantIDForInsert(ctx)

	// Process in batches of 100 to avoid exceeding max query params
	const batchSize = 100
	for start := 0; start < len(entries); start += batchSize {
		end := min(start+batchSize, len(entries))
		batch := entries[start:end]

		var sb strings.Builder
		sb.WriteString(`INSERT INTO embedding_cache (hash, provider, model, embedding, dims, created_at, updated_at, tenant_id) VALUES `)
		args := make([]any, 0, len(batch)*7)
		for i, e := range batch {
			if i > 0 {
				sb.WriteByte(',')
			}
			base := i * 7
			fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d::vector,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+6, base+7)
			args = append(args, e.Hash, provider, model, vectorToString(e.Embedding), len(e.Embedding), now, tenantID)
		}
		sb.WriteString(` ON CONFLICT (hash, provider, model) DO UPDATE SET embedding = EXCLUDED.embedding, dims = EXCLUDED.dims, updated_at = EXCLUDED.updated_at`)

		_, err := s.db.ExecContext(ctx, sb.String(), args...)
		if err != nil {
			// pgvector dimension mismatch — skip cache gracefully
			if strings.Contains(err.Error(), "dimensions") {
				slog.Warn("embedding cache skipped: vector dimension mismatch",
					"provider", provider, "model", model,
					"actual_dims", len(batch[0].Embedding), "error", err)
				return nil
			}
			return fmt.Errorf("batch write embedding cache: %w", err)
		}
	}
	return nil
}
```

**File:** internal/store/pg/memory_embedding_cache.go (L105-130)
```go
// parseVector converts a pgvector string like "[0.1,0.2,0.3]" into []float32.
func parseVector(s string) ([]float32, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return nil, fmt.Errorf("vector string too short: %q", s)
	}
	// Strip surrounding brackets ([] from pgvector, () as fallback)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	if s == "" {
		return nil, nil
	}

	parts := strings.Split(s, ",")
	vec := make([]float32, 0, len(parts))
	for _, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
		if err != nil {
			return nil, fmt.Errorf("parse vector element %q: %w", p, err)
		}
		vec = append(vec, float32(f))
	}
	return vec, nil
}
```

**File:** internal/store/pg/memory_docs.go (L419-474)
```go
// BackfillEmbeddings finds all chunks without embeddings and generates them.
// Processes in batches to avoid memory spikes. Safe to call multiple times.
func (s *PGMemoryStore) BackfillEmbeddings(ctx context.Context) (int, error) {
	if s.provider == nil {
		return 0, fmt.Errorf("no embedding provider configured")
	}

	const batchSize = 50
	total := 0

	for {
		type backfillRow struct {
			ID   uuid.UUID `db:"id"`
			Text string    `db:"text"`
		}
		var chunks []backfillRow
		if err := pkgSqlxDB.SelectContext(ctx, &chunks,
			"SELECT id, text FROM memory_chunks WHERE embedding IS NULL ORDER BY id ASC LIMIT $1", batchSize); err != nil {
			return total, fmt.Errorf("query chunks without embeddings: %w", err)
		}

		if len(chunks) == 0 {
			break
		}

		texts := make([]string, len(chunks))
		for i, c := range chunks {
			texts[i] = c.Text
		}

		embeddings, err := s.provider.Embed(ctx, texts)
		if err != nil {
			return total, fmt.Errorf("generate embeddings: %w", err)
		}

		for i, chunk := range chunks {
			if i >= len(embeddings) {
				break
			}
			vecStr := vectorToString(embeddings[i])
			if _, err := s.db.ExecContext(ctx,
				"UPDATE memory_chunks SET embedding = $1::vector WHERE id = $2",
				vecStr, chunk.ID,
			); err != nil {
				return total, fmt.Errorf("update chunk embedding id=%s: %w", chunk.ID, err)
			}
			total++
		}

		if len(chunks) < batchSize {
			break
		}
	}

	return total, nil
}
```

**File:** tests/integration/v3_mock_providers.go (L12-39)
```go
// mockEmbedProvider returns deterministic vectors based on text content hash.
// Implements store.EmbeddingProvider for integration tests.
type mockEmbedProvider struct {
	dim int
}

func newMockEmbedProvider() *mockEmbedProvider {
	return &mockEmbedProvider{dim: 1536}
}

func (m *mockEmbedProvider) Name() string  { return "mock" }
func (m *mockEmbedProvider) Model() string { return "mock-embed-v1" }

func (m *mockEmbedProvider) Embed(_ context.Context, texts []string) ([][]float32, error) {
	result := make([][]float32, len(texts))
	for i, text := range texts {
		vec := make([]float32, m.dim)
		h := fnv.New32a()
		h.Write([]byte(text))
		seed := h.Sum32()
		for j := range vec {
			seed = seed*1103515245 + 12345
			vec[j] = float32(seed%1000) / 1000.0
		}
		result[i] = vec
	}
	return result, nil
}
```

