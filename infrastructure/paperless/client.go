package paperless

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"resty.dev/v3"

	"github.com/teran/mcp-paperless-ngx/domain"
	"github.com/teran/mcp-paperless-ngx/handlers"
)

var ErrAPIClient = errors.New("API error")

// maxResponseBodySize bounds the size of a single response body (100 MB) to
// prevent memory exhaustion from oversized responses (e.g. a document with a
// very large OCR text).
const maxResponseBodySize = 100 << 20

// defaultUserAgent identifies the client in the outbound User-Agent header
// (P01/N44). It follows the "app-name/version (reference)" convention and is
// never empty, so the header is always present and well-formed even when a
// caller does not override it via SetUserAgent. main overrides it with the
// ldflags-embedded version at construction time.
const defaultUserAgent = "mcp-paperless-ngx/dev (https://github.com/teran/mcp-paperless-ngx)"

// Client is the Paperless-ngx HTTP client implementing domain repositories.
type Client struct {
	baseURL    string
	authToken  string
	httpClient *resty.Client
	logger     *logrus.Entry
	// maxBodySize caps the upstream response body (default maxResponseBodySize,
	// 100 MB). Enforced as a streaming limit during the read (see doRequest).
	maxBodySize int64
	// userAgent is sent as the identifying User-Agent header on every outbound
	// request (P01/N44). Never empty: defaults to defaultUserAgent.
	userAgent string
}

// NewClient creates a new Paperless-ngx API client with the given resty client.
// The caller should provide a *resty.Client configured with RedirectNoPolicy to
// prevent credential forwarding, and a shared Transport for connection reuse.
func NewClient(baseURL, authToken string, httpClient *resty.Client) *Client {
	return &Client{
		baseURL:    baseURL,
		authToken:  authToken,
		httpClient: httpClient,
		userAgent:  defaultUserAgent,
	}
}

// SetLogger attaches a logger to the client. When set, the client emits a
// per-request outbound log record (method, path, sizes, status, duration)
// tagged with the request_id carried in the request context (see L9).
func (c *Client) SetLogger(l *logrus.Entry) *Client {
	c.logger = l
	return c
}

// SetMaxBodySize overrides the maximum allowed upstream response body size
// (default: maxResponseBodySize, 100 MB). Used by tests to exercise the
// oversize path without transferring the full 100 MB.
func (c *Client) SetMaxBodySize(n int64) *Client {
	c.maxBodySize = n
	return c
}

// SetUserAgent overrides the identifying User-Agent header sent on every
// outbound request (default: defaultUserAgent). The value is expected to
// follow the "app-name/version (reference)" convention (P01/N44). An empty
// value is ignored so the header is never left empty or malformed.
func (c *Client) SetUserAgent(ua string) *Client {
	if ua != "" {
		c.userAgent = ua
	}
	return c
}

// Search implements domain.DocumentRepository.
func (c *Client) Search(ctx context.Context, params domain.SearchDocumentsParams) (*domain.PaginatedResult[domain.Document], error) {
	q := buildSearchQuery(params)

	body, err := c.doRequest(ctx, "/api/documents/", q)
	if err != nil {
		return nil, err
	}

	var raw rawPaginatedDocuments
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal documents: %w", err)
	}

	documents := make([]domain.Document, 0, len(raw.Results))
	for _, d := range raw.Results {
		documents = append(documents, d.toDomain())
	}

	return &domain.PaginatedResult[domain.Document]{
		Total:   raw.Count,
		Results: documents,
	}, nil
}

// GetByID implements domain.DocumentRepository.
func (c *Client) GetByID(ctx context.Context, id int) (*domain.Document, error) {
	path := fmt.Sprintf("/api/documents/%d/", id)
	body, err := c.doRequest(ctx, path, nil)
	if err != nil {
		return nil, err
	}

	var raw rawDocument
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal document: %w", err)
	}

	doc := raw.toDomain()
	return &doc, nil
}

// GetCorrespondentByID fetches a single correspondent by ID.
func (c *Client) GetCorrespondentByID(ctx context.Context, id int) (*domain.Correspondent, error) {
	path := fmt.Sprintf("/api/correspondents/%d/", id)
	body, err := c.doRequest(ctx, path, nil)
	if err != nil {
		return nil, err
	}

	var raw rawCorrespondent
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal correspondent: %w", err)
	}

	corr := raw.toDomain()
	return &corr, nil
}

// SearchCorrespondents searches correspondents by name query.
func (c *Client) SearchCorrespondents(ctx context.Context, query string, page, pageSize int) (*domain.PaginatedResult[domain.Correspondent], error) {
	return fetchPaginated(ctx, c, "/api/correspondents/", query, page, pageSize,
		func(body []byte) ([]domain.Correspondent, int, error) {
			var raw rawPaginatedCorrespondents
			if err := json.Unmarshal(body, &raw); err != nil {
				return nil, 0, fmt.Errorf("unmarshal correspondents: %w", err)
			}
			result := make([]domain.Correspondent, 0, len(raw.Results))
			for _, r := range raw.Results {
				result = append(result, r.toDomain())
			}
			return result, raw.Count, nil
		})
}

// GetDocumentTypeByID fetches a single document type by ID.
func (c *Client) GetDocumentTypeByID(ctx context.Context, id int) (*domain.DocumentType, error) {
	path := fmt.Sprintf("/api/document_types/%d/", id)
	body, err := c.doRequest(ctx, path, nil)
	if err != nil {
		return nil, err
	}

	var raw rawDocumentType
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal document type: %w", err)
	}

	dt := raw.toDomain()
	return &dt, nil
}

// ListTags lists all tags, optionally filtered by name.
func (c *Client) ListTags(ctx context.Context, query string, page, pageSize int) (*domain.PaginatedResult[domain.Tag], error) {
	return fetchPaginated(ctx, c, "/api/tags/", query, page, pageSize,
		func(body []byte) ([]domain.Tag, int, error) {
			var raw rawPaginatedTags
			if err := json.Unmarshal(body, &raw); err != nil {
				return nil, 0, fmt.Errorf("unmarshal tags: %w", err)
			}
			result := make([]domain.Tag, 0, len(raw.Results))
			for _, r := range raw.Results {
				result = append(result, r.toDomain())
			}
			return result, raw.Count, nil
		})
}

// fetchPaginated is a generic helper that queries a paginated endpoint,
// unmarshals the results using the provided decode function, and returns
// a PaginatedResult.
func fetchPaginated[T any](ctx context.Context, c *Client, path, query string, page, pageSize int, decode func([]byte) ([]T, int, error)) (*domain.PaginatedResult[T], error) {
	q := url.Values{}
	if query != "" {
		q.Set("name__icontains", query)
	}
	q.Set("page", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(pageSize))

	body, err := c.doRequest(ctx, path, q)
	if err != nil {
		return nil, err
	}

	items, total, err := decode(body)
	if err != nil {
		return nil, err
	}

	return &domain.PaginatedResult[T]{
		Total:   total,
		Results: items,
	}, nil
}

// -- Repository adapters --
//
// Client implements domain.DocumentRepository directly.
// For correspondent and tag repositories we need separate adapter types
// because Go does not allow two methods with the same name on one type.

// CorrespondentRepo adapts Client to domain.CorrespondentRepository.
type CorrespondentRepo struct {
	client *Client
}

// NewCorrespondentRepo creates a new CorrespondentRepo.
func NewCorrespondentRepo(client *Client) *CorrespondentRepo {
	return &CorrespondentRepo{client: client}
}

// Search implements domain.CorrespondentRepository.
func (r *CorrespondentRepo) Search(ctx context.Context, query string, page, pageSize int) (*domain.PaginatedResult[domain.Correspondent], error) {
	return r.client.SearchCorrespondents(ctx, query, page, pageSize)
}

// GetByID implements domain.CorrespondentRepository.
func (r *CorrespondentRepo) GetByID(ctx context.Context, id int) (*domain.Correspondent, error) {
	return r.client.GetCorrespondentByID(ctx, id)
}

// DocumentTypeRepo adapts Client to domain.DocumentTypeRepository.
type DocumentTypeRepo struct {
	client *Client
}

// NewDocumentTypeRepo creates a new DocumentTypeRepo.
func NewDocumentTypeRepo(client *Client) *DocumentTypeRepo {
	return &DocumentTypeRepo{client: client}
}

// GetByID implements domain.DocumentTypeRepository.
func (r *DocumentTypeRepo) GetByID(ctx context.Context, id int) (*domain.DocumentType, error) {
	return r.client.GetDocumentTypeByID(ctx, id)
}

// TagRepo adapts Client to domain.TagRepository.
type TagRepo struct {
	client *Client
}

// NewTagRepo creates a new TagRepo.
func NewTagRepo(client *Client) *TagRepo {
	return &TagRepo{client: client}
}

// List implements domain.TagRepository.
func (r *TagRepo) List(ctx context.Context, query string, page, pageSize int) (*domain.PaginatedResult[domain.Tag], error) {
	return r.client.ListTags(ctx, query, page, pageSize)
}

// -- private HTTP helpers --

func (c *Client) doRequest(ctx context.Context, path string, query url.Values) ([]byte, error) {
	// #nosec G125 -- path is always a server-side constant (e.g. "/api/documents/")
	// or fmt.Sprintf("/api/documents/%d/", id) with an int ID -- never user-controlled,
	// so no path traversal is possible. url.JoinPath is the correct way to join/escape it.
	u, err := url.JoinPath(c.baseURL, path)
	if err != nil {
		return nil, fmt.Errorf("build URL: %w", err)
	}

	// Effective response-body cap (overridable via SetMaxBodySize for tests).
	limit := c.maxBodySize
	if limit <= 0 {
		limit = maxResponseBodySize
	}

	req := c.httpClient.R().
		SetContext(ctx).
		SetHeader("User-Agent", c.userAgent).
		SetHeader("Authorization", "Token "+c.authToken).
		SetHeader("Accept", "application/json").
		// Cap the response body WHILE it is streamed: resty wraps the body in a
		// limitReadCloser that truncates reads at the limit, so an oversized
		// upstream body is never fully buffered before being rejected — this
		// prevents memory-exhaustion DoS (T6). The +1 preserves the existing
		// "exactly maxResponseBodySize is allowed" boundary: resty truncates at
		// the limit, and the post-check below rejects the truncation.
		SetResponseBodyLimit(limit + 1)

	// Forward the request_id from context so server-side and client-side
	// records can be matched across the wire (see L9).
	if requestID := domain.RequestIDFromContext(ctx); requestID != "" {
		req.SetHeader("X-Request-ID", requestID)
	}

	if query != nil {
		req.SetQueryParamsFromValues(query)
	}

	start := time.Now()
	resp, err := req.Get(u)
	duration := time.Since(start)

	// Emit an outbound per-request log record carrying the same request_id.
	if c.logger != nil {
		domain.WithSession(ctx, c.logger).WithFields(logrus.Fields{
			"method":    http.MethodGet,
			"path":      path,
			"in_bytes":  0,
			"out_bytes": respSize(resp),
			"status":    respStatus(resp),
			"duration":  duration,
			"error":     err,
			"has_error": err != nil,
		}).Debug("outbound http request")
	}

	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}

	body := resp.Bytes()

	// resty caps reads at limit+1 during streaming (see SetResponseBodyLimit
	// above), so `body` is at most that many bytes. This check rejects the
	// oversize case (a body truncated at the cap) to prevent memory exhaustion
	// from oversized responses (e.g. a document with very large OCR text).
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("response body too large: %d bytes", len(body))
	}

	if resp.StatusCode() < 200 || resp.StatusCode() >= 300 {
		detail := extractErrorDetail(body, resp.StatusCode())
		return nil, fmt.Errorf("API status=%d: %s: %w", resp.StatusCode(), detail, ErrAPIClient)
	}

	return body, nil
}

// respSize returns the size of the response body, guarding against a nil
// response (e.g. when the request itself failed).
func respSize(resp *resty.Response) int64 {
	if resp == nil {
		return 0
	}
	return resp.Size()
}

// respStatus returns the HTTP status code of the response, guarding against a
// nil response (e.g. when the request itself failed).
func respStatus(resp *resty.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode()
}

// extractErrorDetail extracts a human-readable detail from an error response body.
// It first attempts to parse JSON {"detail": "..."} from Paperless-ngx, then falls
// back to the first line of the body, truncated to 512 bytes to avoid leaking
// large responses in error messages.
func extractErrorDetail(body []byte, statusCode int) string {
	if len(body) == 0 {
		return http.StatusText(statusCode)
	}

	// Try JSON {"detail":"..."} first.
	var errResp struct {
		Detail string `json:"detail"`
	}
	if json.Unmarshal(body, &errResp) == nil && errResp.Detail != "" {
		// Sanitize (strip control chars incl. \n) and truncate to 512 bytes,
		// mirroring the fallback path (SPEC T2/L05).
		detail := handlers.SanitizeLog(errResp.Detail)
		if len(detail) > 512 {
			detail = detail[:512] + "..."
		}
		return detail
	}

	// Fallback: take first line, sanitize.
	detail := string(body)
	if idx := strings.IndexAny(detail, "\n\r"); idx >= 0 {
		detail = detail[:idx]
	}
	if len(detail) > 512 {
		detail = detail[:512] + "..."
	}
	return detail
}

func buildSearchQuery(params domain.SearchDocumentsParams) url.Values {
	q := url.Values{}
	if params.Query != "" {
		q.Set("query", params.Query)
	}
	if params.CorrespondentID > 0 {
		q.Set("correspondent__id", strconv.Itoa(params.CorrespondentID))
	}
	for _, tid := range params.TagIDs {
		q.Add("tags__id__all", strconv.Itoa(tid))
	}
	if params.CreatedAfter != "" {
		q.Set("created__date__gte", params.CreatedAfter)
	}
	if params.CreatedBefore != "" {
		q.Set("created__date__lte", params.CreatedBefore)
	}
	q.Set("page", strconv.Itoa(params.Page))
	q.Set("page_size", strconv.Itoa(params.PageSize))

	return q
}
