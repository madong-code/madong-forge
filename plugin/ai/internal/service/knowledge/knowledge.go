// Package knowledge implements document chunking, keyword/vector hybrid
// retrieval, knowledge base/doc/chunk CRUD helpers and reparse processing,
// mirroring PHP app/service/knowledge/KnowledgeSearcher.php and the knowledge
// sections of adminapi/controller/KnowledgeController.php.
package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	llm "madong/plugin/ai/internal/service/llm"
	"madong/plugin/ai/internal/support"
)

// SearchItem is one scored chunk returned by Search.
type SearchItem struct {
	ChunkID  string  `json:"chunk_id"`
	DocID    string  `json:"doc_id"`
	DocTitle string  `json:"doc_title"`
	KBID     string  `json:"kb_id"`
	Seq      int64   `json:"seq"`
	Content  string  `json:"content"`
	Score    float64 `json:"score"`
}

// SearchResult matches the PHP search response shape.
type SearchResult struct {
	Items    []SearchItem `json:"items"`
	Mode     string       `json:"mode"`
	Degraded bool         `json:"degraded"`
}

// ErrEmptyEmbedding indicates the embedding endpoint returned no vector.
var ErrEmptyEmbedding = errors.New("ai_model_embedding_required")

var asciiWordRe = regexp.MustCompile(`[a-z0-9_]+`)

// Searcher mirrors PHP KnowledgeSearcher: keyword BM25-like scoring plus a
// vector/cosine hybrid layer driven by llm.ResolveEmbedding + Client.Embed.
type Searcher struct{}

// Mode reports the baseline retrieval strategy.
func (Searcher) Mode() string { return "keyword" }

// EmbeddingKey returns the KV key holding a chunk's embedding vector.
func EmbeddingKey(chunkID int64) string {
	return "ai:kb:embed:" + strconv.FormatInt(chunkID, 10)
}

const embeddingTTL = 30 * 24 * time.Hour

// Enqueue publishes a queue job in the PHP Webman\RedisQueue\Client format.
func Enqueue(ctx context.Context, queue string, payload map[string]any) error {
	if queue == "" {
		queue = "ai:agent"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return support.Store(ctx).RPush(ctx, queue, string(raw))
}

// Tokenize mirrors PHP KnowledgeSearcher::tokenize(): ASCII words >= 2 chars
// plus Han character bigrams, falling back to the full lowercased query.
func Tokenize(query string) map[string]int {
	q := strings.ToLower(strings.TrimSpace(query))
	terms := map[string]int{}
	for _, word := range asciiWordRe.FindAllString(q, -1) {
		if utf8.RuneCountInString(word) >= 2 {
			terms[word]++
		}
	}
	var han []rune
	for _, r := range q {
		if unicode.Is(unicode.Han, r) {
			han = append(han, r)
		}
	}
	for i := 0; i+1 < len(han); i++ {
		terms[string(han[i:i+2])]++
	}
	if len(terms) == 0 && q != "" {
		terms[q] = 1
	}
	return terms
}

// CosineSimilarity computes cosine similarity between two equal-dimension
// embeddings; mismatched or empty vectors score zero.
func CosineSimilarity(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// ChunkText splits text by runes with overlap, mirroring PHP indexText().
func ChunkText(text string, size, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if size < 200 {
		size = 200
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap > 300 {
		overlap = 300
	}
	if overlap >= size {
		overlap = size - 1
	}
	runes := []rune(text)
	total := len(runes)
	step := size - overlap
	if step < 1 {
		step = 1
	}
	var out []string
	for start := 0; start < total; start += step {
		end := start + size
		if end > total {
			end = total
		}
		out = append(out, string(runes[start:end]))
		if end >= total {
			break
		}
	}
	return out
}

// Search runs keyword retrieval and augments it with vector cosine similarity
// when an embedding model is configured and chunk vectors are available.
func (Searcher) Search(ctx context.Context, kbIDs []int64, query string, topK int) (SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return SearchResult{Items: []SearchItem{}, Mode: "keyword", Degraded: false}, nil
	}
	if topK < 1 {
		topK = 1
	}
	if topK > 10 {
		topK = 10
	}
	q := db.Table("ai_knowledge_chunk")
	if len(kbIDs) > 0 {
		q = q.WhereIn("kb_id", kbIDs)
	}
	candidates, err := q.OrderBy("id").Limit(3000).Get[models.KnowledgeChunk](ctx)
	if err != nil || len(candidates) == 0 {
		return SearchResult{Items: []SearchItem{}, Mode: "keyword", Degraded: false}, nil
	}

	terms := Tokenize(query)
	total := float64(max(1, len(candidates)))
	keyword := map[int64]float64{}
	maxKeyword := 0.0
	for _, chunk := range candidates {
		content := strings.ToLower(chunk.Content)
		score := 0.0
		for term, tf := range terms {
			cnt := strings.Count(content, term)
			if cnt > 0 {
				score += float64(min(5, cnt)) * math.Log(1+total/(1+float64(tf)))
			}
		}
		if score > 0 {
			keyword[chunk.ID] = score
			if score > maxKeyword {
				maxKeyword = score
			}
		}
	}

	mode := "keyword"
	degraded := false
	vectors := map[int64]float64{}
	vec, embedErr := EmbedQuery(ctx, query)
	if embedErr == nil && len(vec) > 0 {
		vectors = VectorScores(ctx, candidates, vec)
		if len(vectors) > 0 {
			mode = "hybrid"
		}
	} else if embedErr != nil && embedErr != llm.ErrModelNotConfigured {
		// Embedding model exists upstream but failed: degrade to keyword.
		degraded = true
	}

	scores := map[int64]float64{}
	for _, chunk := range candidates {
		kw := keyword[chunk.ID]
		norm := 0.0
		if maxKeyword > 0 {
			norm = kw / maxKeyword
		}
		vs := vectors[chunk.ID]
		score := norm + vs*1.5
		if score > 0 {
			scores[chunk.ID] = score
		}
	}
	type scored struct {
		chunk models.KnowledgeChunk
		score float64
	}
	var ranked []scored
	for _, chunk := range candidates {
		if s, ok := scores[chunk.ID]; ok {
			ranked = append(ranked, scored{chunk: chunk, score: s})
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].chunk.ID > ranked[j].chunk.ID
		}
		return ranked[i].score > ranked[j].score
	})
	maxScore := 0.0
	if len(ranked) > 0 {
		maxScore = ranked[0].score
	}
	docs, _ := db.Table("ai_knowledge_doc").WhereIn("id", docIDsFromChunks(candidates)).Get[models.KnowledgeDoc](ctx)
	docTitles := map[int64]string{}
	for _, d := range docs {
		docTitles[d.ID] = d.Title
	}
	items := []SearchItem{}
	for _, row := range ranked {
		if maxScore > 0 && row.score < maxScore*0.15 {
			continue
		}
		if len(items) >= topK {
			break
		}
		items = append(items, SearchItem{
			ChunkID:  strconv.FormatInt(row.chunk.ID, 10),
			DocID:    strconv.FormatInt(row.chunk.DocID, 10),
			DocTitle: docTitles[row.chunk.DocID],
			KBID:     strconv.FormatInt(row.chunk.KBID, 10),
			Seq:      row.chunk.Seq,
			Content:  row.chunk.Content,
			Score:    math.Round(row.score*10000) / 10000,
		})
	}
	return SearchResult{Items: items, Mode: mode, Degraded: degraded}, nil
}

// KeywordSearch exposes the keyword-only half of retrieval.
func (Searcher) KeywordSearch(ctx context.Context, kbIDs []int64, query string, topK int) ([]SearchItem, error) {
	res, err := (Searcher{}).Search(ctx, kbIDs, query, topK)
	return res.Items, err
}

// VectorScores returns cosine similarity for chunks that have cached embeddings.
func VectorScores(ctx context.Context, chunks []models.KnowledgeChunk, queryVec []float64) map[int64]float64 {
	out := map[int64]float64{}
	store := support.Store(ctx)
	for _, c := range chunks {
		raw, ok, err := store.Get(ctx, EmbeddingKey(c.ID))
		if err != nil || !ok || raw == "" {
			continue
		}
		var vec []float64
		if json.Unmarshal([]byte(raw), &vec) != nil || len(vec) == 0 {
			continue
		}
		if sim := CosineSimilarity(queryVec, vec); sim > 0 {
			out[c.ID] = sim
		}
	}
	return out
}

// EmbedQuery resolves the embedding model and embeds one query string.
func EmbedQuery(ctx context.Context, text string) ([]float64, error) {
	m, err := llm.ResolveEmbedding(ctx)
	if err != nil {
		return nil, err
	}
	vecs, err := (llm.Client{}).Embed(ctx, m, []string{text})
	if err != nil || len(vecs) == 0 {
		if err == nil {
			err = ErrEmptyEmbedding
		}
		return nil, err
	}
	return vecs[0], nil
}

// EmbedTexts resolves the embedding model and embeds inputs in small batches.
func EmbedTexts(ctx context.Context, inputs []string) (llm.ModelContext, [][]float64, error) {
	m, err := llm.ResolveEmbedding(ctx)
	if err != nil {
		return llm.ModelContext{}, nil, err
	}
	var all [][]float64
	for start := 0; start < len(inputs); start += 16 {
		end := min(start+16, len(inputs))
		vecs, err := (llm.Client{}).Embed(ctx, m, inputs[start:end])
		if err != nil {
			return m, nil, err
		}
		all = append(all, vecs...)
	}
	return m, all, nil
}

// IndexText chunks text, replaces the document's chunks, updates counters and
// best-effort computes/stores embeddings when an embedding model is available.
func (Searcher) IndexText(ctx context.Context, doc *models.KnowledgeDoc, kb *models.KnowledgeBase, text string) error {
	text = strings.TrimSpace(text)
	now := support.NowUnix()
	if text == "" {
		_, err := db.Table("ai_knowledge_doc").WhereEq("id", doc.ID).Update(ctx, db.Values{
			"parse_status": "ready", "updated_at": now,
		})
		return err
	}
	if err := DeleteChunks(ctx, doc.ID); err != nil {
		return err
	}
	size := int(kb.ChunkSize)
	if size < 200 {
		size = 200
	}
	overlap := int(kb.ChunkOverlap)
	if overlap < 0 {
		overlap = 0
	}
	if overlap > 300 {
		overlap = 300
	}
	parts := ChunkText(text, size, overlap)
	length := utf8.RuneCountInString(text)
	chunks := make([]models.KnowledgeChunk, 0, len(parts))
	for i, piece := range parts {
		chunks = append(chunks, models.KnowledgeChunk{
			ID:           snowflake.Next(),
			TenantID:     kb.TenantID,
			KBID:         kb.ID,
			DocID:        doc.ID,
			Seq:          int64(i + 1),
			Content:      piece,
			CharLen:      int64(utf8.RuneCountInString(piece)),
			VectorStatus: "none",
			CreatedAt:    &now,
			CreatedBy:    doc.CreatedBy,
		})
	}
	for _, c := range chunks {
		vals := db.Values{
			"id": c.ID, "tenant_id": c.TenantID, "kb_id": c.KBID,
			"doc_id": c.DocID, "seq": c.Seq, "content": c.Content,
			"char_len": c.CharLen, "vector_status": c.VectorStatus,
			"vector_id": "", "embedding_model_id": 0,
			"created_at": now, "created_by": c.CreatedBy,
		}
		if err := db.Table("ai_knowledge_chunk").Insert(ctx, vals); err != nil {
			return err
		}
	}
	_, err := db.Table("ai_knowledge_doc").WhereEq("id", doc.ID).Update(ctx, db.Values{
		"parse_status": "ready", "chunk_count": len(chunks),
		"char_count": length, "vector_status": "none",
		"error_msg": "", "parsed_at": now, "updated_at": now,
	})
	if err != nil {
		return err
	}
	_, err = db.Table("ai_knowledge_base").WhereEq("id", kb.ID).Update(ctx, db.Values{
		"chunk_count": kb.ChunkCount + int64(len(chunks)),
		"total_chars": kb.TotalChars + int64(length),
		"updated_at":  now,
	})
	if err != nil {
		return err
	}
	EmbedChunks(ctx, chunks)
	return nil
}

// EmbedChunks computes and caches embeddings for the given chunks (best effort).
func EmbedChunks(ctx context.Context, chunks []models.KnowledgeChunk) {
	if len(chunks) == 0 {
		return
	}
	inputs := make([]string, len(chunks))
	for i, c := range chunks {
		inputs[i] = c.Content
	}
	m, vecs, err := EmbedTexts(ctx, inputs)
	if err != nil || len(vecs) != len(chunks) {
		return
	}
	store := support.Store(ctx)
	for i, vec := range vecs {
		if len(vec) == 0 {
			continue
		}
		raw, err := json.Marshal(vec)
		if err != nil {
			continue
		}
		_ = store.Set(ctx, EmbeddingKey(chunks[i].ID), string(raw), embeddingTTL)
		_, _ = db.Table("ai_knowledge_chunk").WhereEq("id", chunks[i].ID).Update(ctx, db.Values{
			"vector_status": "embedded", "embedding_model_id": m.ModelID,
			"vector_id": m.ModelCode + ":" + strconv.FormatInt(chunks[i].ID, 10),
		})
	}
	docSeen := map[int64]bool{}
	for _, c := range chunks {
		if docSeen[c.DocID] {
			continue
		}
		docSeen[c.DocID] = true
		_, _ = db.Table("ai_knowledge_doc").WhereEq("id", c.DocID).Update(ctx, db.Values{
			"vector_status": "ready", "updated_at": support.NowUnix(),
		})
	}
}

// DeleteChunks hard-deletes chunks of a document together with cached vectors.
func DeleteChunks(ctx context.Context, docID int64) error {
	rows, err := db.Table("ai_knowledge_chunk").WhereEq("doc_id", docID).Get[models.KnowledgeChunk](ctx)
	if err != nil {
		return err
	}
	if _, err := db.Table("ai_knowledge_chunk").WhereEq("doc_id", docID).Delete(ctx); err != nil {
		return err
	}
	store := support.Store(ctx)
	for _, c := range rows {
		_ = store.Del(ctx, EmbeddingKey(c.ID))
	}
	return nil
}

// ListBases returns a page of knowledge bases plus total count.
func ListBases(ctx context.Context, keyword, scope string, page, limit int) ([]models.KnowledgeBase, int, error) {
	q := db.Table("ai_knowledge_base").WhereNull("deleted_at")
	if keyword != "" {
		q = q.WhereLike("name", "%"+keyword+"%", false)
	}
	if scope != "" {
		q = q.WhereEq("scope", scope)
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).Get[models.KnowledgeBase](ctx)
	return rows, total, err
}

// CreateBase inserts a knowledge base and sets its vector_collection.
func CreateBase(ctx context.Context, name, description, scope string, chunkSize, chunkOverlap int, status, ownerID int64) (models.KnowledgeBase, error) {
	now := support.NowUnix()
	id := snowflake.Next()
	ownerType := "admin"
	kb := models.KnowledgeBase{
		ID: id, TenantID: 0, Name: name, Description: description,
		OwnerType: ownerType, OwnerID: ownerID, Scope: scope,
		ChunkSize: int64(chunkSize), ChunkOverlap: int64(chunkOverlap),
		VectorCollection: "ai_" + strconv.FormatInt(id, 10), Status: status,
		CreatedAt: &now, UpdatedAt: &now, CreatedBy: ownerID,
	}
	err := db.Table("ai_knowledge_base").Insert(ctx, db.Values{
		"id": kb.ID, "tenant_id": kb.TenantID, "name": kb.Name,
		"description": kb.Description, "owner_type": kb.OwnerType,
		"owner_id": kb.OwnerID, "scope": kb.Scope,
		"chunk_size": kb.ChunkSize, "chunk_overlap": kb.ChunkOverlap,
		"vector_collection": kb.VectorCollection, "status": kb.Status,
		"created_at": now, "updated_at": now, "created_by": ownerID,
	})
	return kb, err
}

// UpdateBase persists editable fields of a knowledge base.
func UpdateBase(ctx context.Context, id int64, name, description, scope string, chunkSize, chunkOverlap int, status int64) error {
	_, err := db.Table("ai_knowledge_base").WhereEq("id", id).Update(ctx, db.Values{
		"name": name, "description": description, "scope": scope,
		"chunk_size": chunkSize, "chunk_overlap": chunkOverlap,
		"status": status, "updated_at": support.NowUnix(),
	})
	return err
}

// DeleteBase soft-deletes a base, its docs and all their chunks.
func DeleteBase(ctx context.Context, id int64) error {
	docs, err := db.Table("ai_knowledge_doc").WhereEq("kb_id", id).WhereNull("deleted_at").Get[models.KnowledgeDoc](ctx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err := DeleteChunks(ctx, doc.ID); err != nil {
			return err
		}
	}
	now := support.NowUnix()
	if _, err := db.Table("ai_knowledge_doc").WhereEq("kb_id", id).Update(ctx, db.Values{"deleted_at": now}); err != nil {
		return err
	}
	_, err = db.Table("ai_knowledge_base").WhereEq("id", id).Update(ctx, db.Values{"deleted_at": now})
	return err
}

// ListDocs returns a page of documents for one knowledge base.
func ListDocs(ctx context.Context, kbID int64, page, limit int) ([]models.KnowledgeDoc, int, error) {
	q := db.Table("ai_knowledge_doc").WhereEq("kb_id", kbID).WhereNull("deleted_at")
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).Get[models.KnowledgeDoc](ctx)
	return rows, total, err
}

// ListChunks returns a page of chunks for one document ordered by seq.
func ListChunks(ctx context.Context, docID int64, page, limit int) ([]models.KnowledgeChunk, int, error) {
	q := db.Table("ai_knowledge_chunk").WhereEq("doc_id", docID)
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderBy("seq").Offset((page - 1) * limit).Limit(limit).Get[models.KnowledgeChunk](ctx)
	return rows, total, err
}

// CreateDoc inserts a pending knowledge doc and increments the base doc_count.
func CreateDoc(ctx context.Context, kbID int64, title, sourceType string, fileID int64,
	sourceURL, fileName, fileExt string, fileSize int64) (models.KnowledgeDoc, error) {
	now := support.NowUnix()
	doc := models.KnowledgeDoc{
		ID: snowflake.Next(), TenantID: 0, KBID: kbID, Title: title,
		SourceType: sourceType, FileID: fileID, SourceURL: sourceURL,
		FileName: fileName, FileExt: fileExt, FileSize: fileSize,
		ParseStatus: "pending", VectorStatus: "none",
		CreatedAt: &now, UpdatedAt: &now,
	}
	err := db.Table("ai_knowledge_doc").Insert(ctx, db.Values{
		"id": doc.ID, "tenant_id": doc.TenantID, "kb_id": doc.KBID,
		"title": doc.Title, "source_type": doc.SourceType, "file_id": doc.FileID,
		"source_url": doc.SourceURL, "file_name": doc.FileName,
		"file_ext": doc.FileExt, "file_size": doc.FileSize,
		"parse_status": doc.ParseStatus, "vector_status": doc.VectorStatus,
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return doc, err
	}
	if kb, err := db.Table("ai_knowledge_base").WhereEq("id", kbID).First[models.KnowledgeBase](ctx); err == nil {
		_, _ = db.Table("ai_knowledge_base").WhereEq("id", kbID).Update(ctx, db.Values{
			"doc_count": kb.DocCount + 1, "updated_at": now,
		})
	}
	return doc, nil
}

// DeleteDoc removes chunks and soft-deletes the doc.
func DeleteDoc(ctx context.Context, docID int64) error {
	if err := DeleteChunks(ctx, docID); err != nil {
		return err
	}
	_, err := db.Table("ai_knowledge_doc").WhereEq("id", docID).Update(ctx, db.Values{
		"deleted_at": support.NowUnix(),
	})
	return err
}

// ReparseDoc clears chunks, resets parse status and queues a parse job.
func ReparseDoc(ctx context.Context, docID int64, queue string) error {
	if err := DeleteChunks(ctx, docID); err != nil {
		return err
	}
	_, err := db.Table("ai_knowledge_doc").WhereEq("id", docID).Update(ctx, db.Values{
		"parse_status": "pending", "vector_status": "none",
		"error_msg": "", "updated_at": support.NowUnix(),
	})
	if err != nil {
		return err
	}
	return Enqueue(ctx, queue, map[string]any{
		"type": "kb_process", "doc_id": strconv.FormatInt(docID, 10), "mode": "parse",
	})
}

// ProcessDoc performs the worker-side kb_process job: parse the source into
// text and index it as chunks.
func ProcessDoc(ctx context.Context, docID int64) error {
	doc, err := db.Table("ai_knowledge_doc").WhereEq("id", docID).First[models.KnowledgeDoc](ctx)
	if err != nil || doc.ID == 0 {
		return nil
	}
	_, _ = db.Table("ai_knowledge_doc").WhereEq("id", docID).Update(ctx, db.Values{
		"parse_status": "parsing", "updated_at": support.NowUnix(),
	})
	text := ""
	switch doc.SourceType {
	case "url":
		text = doc.SourceURL
	default:
		if doc.FileID > 0 {
			f, err := db.Table("ai_file").WhereEq("id", doc.FileID).WhereEq("status", 1).First[models.File](ctx)
			if err == nil && f.ID != 0 {
				text = support.StrOf(f.TextExtracted)
				if text == "" && f.Path != "" && (support.FileText{}).Supports(f.Ext) {
					abs := (support.ArtifactStorage{}).Abs(f.Path)
					text = (support.FileText{}).Extract(abs, f.Ext)
				}
			}
		}
	}
	if strings.TrimSpace(text) == "" {
		_, _ = db.Table("ai_knowledge_doc").WhereEq("id", docID).Update(ctx, db.Values{
			"parse_status": "failed", "error_msg": "文件文本为空或格式不支持",
			"updated_at": support.NowUnix(),
		})
		return nil
	}
	kb, err := db.Table("ai_knowledge_base").WhereEq("id", doc.KBID).WhereNull("deleted_at").First[models.KnowledgeBase](ctx)
	if err != nil || kb.ID == 0 {
		return nil
	}
	if err := (Searcher{}).IndexText(ctx, &doc, &kb, text); err != nil {
		msg := err.Error()
		if len(msg) > 250 {
			msg = msg[:250]
		}
		_, _ = db.Table("ai_knowledge_doc").WhereEq("id", docID).Update(ctx, db.Values{
			"parse_status": "failed", "error_msg": msg, "updated_at": support.NowUnix(),
		})
		return err
	}
	return nil
}

func docIDsFromChunks(chunks []models.KnowledgeChunk) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, c := range chunks {
		if !seen[c.DocID] {
			seen[c.DocID] = true
			out = append(out, c.DocID)
		}
	}
	return out
}
