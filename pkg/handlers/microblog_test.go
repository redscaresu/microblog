package handlers_test

import (
	"encoding/json"
	"errors"
	"io"
	"microblog/pkg/cache"
	"microblog/pkg/handlers"
	"microblog/pkg/models"
	"microblog/pkg/repository"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkdown(t *testing.T) {
	input := `> This is a test blockquote`
	output := handlers.RenderMarkdown(input)
	assert.Contains(t, output, "<blockquote>")
	assert.Contains(t, output, "This is a test blockquote")
}

func TestMarkdownAgain(t *testing.T) {
	input := `> "What has been will be again,
> what has been done will be done again;
> there is nothing new under the sun."

Can the past provide us with a lens with which to understand the present in terms of what the impact of AI tooling will have on software development?

I read this article, which I think articulates perfectly the skepticism software engineers have towards AI coding assistants.`

	output := handlers.RenderMarkdown(input)
	assert.Contains(t, output, "<blockquote>")
	assert.Contains(t, output, "<p>Can the past provide us with a lens")
	assert.Contains(t, output, "AI coding assistants")
}

func TestListenAndServe_NoCache(t *testing.T) {
	t.Setenv(handlers.EmailOctopusScriptURL, "")
	t.Setenv(handlers.EmailOctopusFormID, "")

	id := uuid.New()
	blogPost := &models.BlogPost{
		ID:            id,
		Name:          "foo",
		Title:         "foo",
		Content:       "boo",
		FormattedDate: "1 June, 2025"}
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{blogPost}}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	resp, err := http.Get(server.URL)
	require.NoError(t, err)

	read, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	got := string(read)
	assert.Contains(t, got, "<h2><a href=\"/post/foo\">foo</a></h2>")
	assert.NotContains(t, got, "<h2><a href=\"/post/foo\"><p>foo</p>")
	assert.Contains(t, got, `<div class="post-preview">boo</div>`)
	assert.Contains(t, got, "<h3>1 June, 2025</h3>")
	assert.Contains(t, got, "<title>Ashouri</title>")
	assert.Contains(t, got, ">GitHub</a>")
	assert.Contains(t, got, ">LinkedIn</a>")
	assert.Contains(t, got, "This blog is powered by this")
	assert.NotContains(t, got, "Newsletter signup")
	assert.NotContains(t, got, "I am a software engineer who loves writing Go")
}

func TestHomeRendersNewsletterWhenEmailOctopusConfigured(t *testing.T) {
	t.Setenv(handlers.EmailOctopusScriptURL, "https://eomail5.com/form/f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc.js")
	t.Setenv(handlers.EmailOctopusFormID, "f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc")

	id := uuid.New()
	blogPost := &models.BlogPost{
		ID:            id,
		Name:          "foo",
		Title:         "foo",
		Content:       "boo",
		FormattedDate: "1 June, 2025"}
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{blogPost}}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	resp, err := http.Get(server.URL)
	require.NoError(t, err)
	defer resp.Body.Close()

	read, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	got := string(read)
	assert.Contains(t, got, "Newsletter signup")
	assert.Contains(t, got, `script async src="https://eomail5.com/form/f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc.js"`)
	assert.Contains(t, got, `data-form="f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc"`)
}

func TestBlogPostRendersNewsletterWhenEmailOctopusConfigured(t *testing.T) {
	t.Setenv(handlers.EmailOctopusScriptURL, "https://eomail5.com/form/f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc.js")
	t.Setenv(handlers.EmailOctopusFormID, "f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc")

	id := uuid.New()
	blogPost := &models.BlogPost{ID: id, Name: "testtitle", Title: "Test Title", Content: "Test Content", FormattedDate: "1 June, 2025"}
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{blogPost}}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	resp, err := http.Get(server.URL + "/post/testtitle")
	require.NoError(t, err)
	defer resp.Body.Close()

	read, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	got := string(read)
	assert.Contains(t, got, "<h1>Test Title</h1>")
	assert.NotContains(t, got, "<h1><p>Test Title</p>")
	assert.Contains(t, got, "Test Title")
	assert.Contains(t, got, "Newsletter signup")
	assert.Contains(t, got, `script async src="https://eomail5.com/form/f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc.js"`)
	assert.Contains(t, got, `data-form="f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc"`)
}

func TestListenAndServe_CacheHit(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	blogPost := &models.BlogPost{
		ID:            id,
		Name:          "foo",
		Title:         "foo",
		Content:       "boo",
		FormattedDate: "1 June, 2025"}
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{blogPost}}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	// cache is empty
	require.Len(t, cache.BlogPosts, 0)

	resp, err := http.Get(server.URL)
	require.NoError(t, err)

	// Database accessed
	require.Equal(t, 1, store.AccessCounter)

	// cache is hydrated on the first Get to the homepage
	require.Len(t, cache.BlogPosts, 1)
	require.Equal(t, []*models.BlogPost{
		{
			Title:         "<p>foo</p>\n",
			TitleNonHTML:  "foo",
			Name:          "foo",
			Content:       "<p>boo</p>\n",
			ID:            id,
			FormattedDate: blogPost.FormattedDate,
		},
	},
		cache.BlogPosts)

	read, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	got := string(read)
	assert.Contains(t, got, "<h2><a href=\"/post/foo\">foo</a></h2>")
	assert.NotContains(t, got, "<h2><a href=\"/post/foo\"><p>foo</p>")
	assert.Contains(t, got, `<div class="post-preview">boo</div>`)
	assert.Contains(t, got, "<h3>1 June, 2025</h3>")

	// test cache hit
	resp, err = http.Get(server.URL)
	require.NoError(t, err)

	// Database has still only been accessed once which means the cache has been used
	require.Equal(t, 1, store.AccessCounter)

	read, err = io.ReadAll(resp.Body)
	require.NoError(t, err)

	got = string(read)
	assert.Contains(t, got, "<h2><a href=\"/post/foo\">foo</a></h2>")
	assert.NotContains(t, got, "<h2><a href=\"/post/foo\"><p>foo</p>")
	assert.Contains(t, got, `<div class="post-preview">boo</div>`)
	assert.Contains(t, got, "<h3>1 June, 2025</h3>")
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	resp, err := http.Get(server.URL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "ok", string(body))
}

func TestSubmitHandler(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	form := url.Values{}
	form.Add("title", "Original Title")
	form.Add("content", "Original Content")

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/post/new", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("foo", "foo")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var createdPost models.BlogPost
	err = json.NewDecoder(resp.Body).Decode(&createdPost)
	require.NoError(t, err)
	assert.Equal(t, "Original Title", createdPost.Title)
	assert.Equal(t, "Original Content", createdPost.Content)
	assert.Equal(t, createdPost.ID, createdPost.ID)
}

func TestUpdatePostHandler(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	form := url.Values{}
	form.Add("title", "Original Title")
	form.Add("content", "Original Content")

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/post/new", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("foo", "foo")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var createdPost models.BlogPost
	err = json.NewDecoder(resp.Body).Decode(&createdPost)
	require.NoError(t, err)

	editForm := url.Values{}
	editForm.Add("id", createdPost.ID.String())
	editForm.Add("title", "Updated Title")
	editForm.Add("content", "Updated Content")

	reqEdit, err := http.NewRequest(http.MethodPost, server.URL+"/api/post/edit", strings.NewReader(editForm.Encode()))
	require.NoError(t, err)
	reqEdit.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqEdit.SetBasicAuth("foo", "foo")

	editResp, err := http.DefaultClient.Do(reqEdit)
	require.NoError(t, err)
	defer editResp.Body.Close()

	require.Equal(t, http.StatusOK, editResp.StatusCode)

	updatedPost, err := store.GetByID(createdPost.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedPost)

	assert.Equal(t, "Updated Title", updatedPost.Title)
	assert.Equal(t, "Updated Content", updatedPost.Content)
	assert.Equal(t, createdPost.ID, updatedPost.ID)

	// Assert that the cache has been hydrated when a blogpost is updated
	assert.Equal(t, "<p>Updated Title</p>\n", cache.BlogPosts[0].Title)
	assert.Equal(t, "<p>Updated Content</p>\n", cache.BlogPosts[0].Content)
}

func TestUpdateHandlerBasicAuthError(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	req, err := http.NewRequest("GET", server.URL+"/api/post/new", nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestEditPostHandlerBasicAuthError(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	req, err := http.NewRequest("GET", server.URL+"/admin/post/edit/doesnotexist", nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestSubmitHandlerBasicAuthError(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	req, err := http.NewRequest("GET", server.URL+"/admin/post/new", nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestIsAuthenticatedWhenCorrectPasswordProvidedReturnsTrue(t *testing.T) {

	t.Setenv(handlers.MicroblogToken, "password123")

	got := handlers.IsAuthenticated("password123")
	want := true

	assert.Equal(t, want, got)
}

func TestIsAuthenticatedReturnsFalseWhenIncorrectPasswordProvided(t *testing.T) {

	t.Setenv(handlers.MicroblogToken, "password123")

	got := handlers.IsAuthenticated("hotdog")
	want := false

	assert.Equal(t, want, got)
}

func TestGetBlogPostByName_ServesFromCacheOnSubsequentRequests(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	blogPost := &models.BlogPost{ID: id, Name: "testtitle", Title: "Test Title", Content: "Test Content", FormattedDate: "1 June, 2025"}
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{blogPost}}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	// First request
	req1, err := http.NewRequest(http.MethodGet, server.URL+"/post/testtitle", nil)
	require.NoError(t, err)
	resp1, err := http.DefaultClient.Do(req1)
	require.NoError(t, err)
	defer resp1.Body.Close()
	require.Equal(t, http.StatusOK, resp1.StatusCode)
	assert.Equal(t, 1, store.AccessCounter)

	body1, err := io.ReadAll(resp1.Body)
	require.NoError(t, err)
	content1 := string(body1)
	assert.Contains(t, content1, "Test Title")
	assert.Contains(t, content1, "Test Content")

	// Second request should use cache
	req2, err := http.NewRequest(http.MethodGet, server.URL+"/post/testtitle", nil)
	require.NoError(t, err)

	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	//Confirm that we only accessed the database once and served this from cache.
	assert.Equal(t, 1, store.AccessCounter)

	body2, err := io.ReadAll(resp2.Body)
	require.NoError(t, err)
	content2 := string(body2)

	// Contents should be the same
	assert.Equal(t, content1, content2)
}

func TestGetBlogPostByName_NoCache(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	blogPost := &models.BlogPost{ID: id, Name: "testtitle", Title: "Test Title", Content: "Test Content", FormattedDate: "1 June, 2025"}
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{blogPost}}
	cache := cache.New([]*models.BlogPost{}, &sync.Mutex{})

	server := newTestServer(t, store, cache)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/post/testtitle", nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	// database should be access once here
	assert.Equal(t, 1, store.AccessCounter)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	content1 := string(body)
	assert.Contains(t, content1, "Test Title")
	assert.Contains(t, content1, "Test Content")
}

func TestGetBlogPostByName_UnknownPostReturnsNotFound(t *testing.T) {
	t.Parallel()

	server := newTestServer(t, &repository.MemoryPostStore{}, cache.New(nil, &sync.Mutex{}))
	defer server.Close()

	resp, err := http.Get(server.URL + "/post/doesnotexist")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestNewPostURLs(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{}
	server := newTestServer(t, store, cache.New(nil, &sync.Mutex{}))
	defer server.Close()

	for _, tc := range []struct {
		title, wantName string
		wantStatus      int
	}{
		{"The dark infra factory: part 3", "the-dark-infra-factory-part-3", http.StatusOK},
		{" Don't -- panic! ", "dont-panic", http.StatusOK},
		{"Café №1", "café-1", http.StatusOK},
		{"The Dark Infra Factory, Part 3", "", http.StatusConflict},
		{"???", "", http.StatusBadRequest},
	} {
		before := len(store.BlogPosts)
		form := url.Values{"title": {tc.title}, "content": {"content"}}
		req, err := http.NewRequest(http.MethodPost, server.URL+"/api/post/new", strings.NewReader(form.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth("foo", "foo")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()

		assert.Equal(t, tc.wantStatus, resp.StatusCode, tc.title)
		if tc.wantStatus != http.StatusOK {
			assert.Len(t, store.BlogPosts, before, tc.title)
			continue
		}
		require.Len(t, store.BlogPosts, before+1, tc.title)
		assert.Equal(t, tc.wantName, store.BlogPosts[before].Name)

		page, err := http.Get(server.URL + "/post/" + url.PathEscape(tc.wantName))
		require.NoError(t, err)
		page.Body.Close()
		assert.Equal(t, http.StatusOK, page.StatusCode, tc.wantName)
	}
}

func TestWriteEndpointsRejectForgedRequests(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{{ID: id, Name: "foo", Title: "foo"}}}
	server := newTestServer(t, store, cache.New(nil, &sync.Mutex{}))
	defer server.Close()

	query := "?title=evil&content=evil&id=" + id.String()
	for _, path := range []string{"/api/post/new", "/api/post/edit", "/api/post/delete/" + id.String()} {
		for _, tc := range []struct {
			method, fetchSite, origin string
			want                      int
		}{
			{http.MethodGet, "", "", http.StatusMethodNotAllowed},
			{http.MethodPost, "cross-site", "https://evil.example", http.StatusForbidden},
			{http.MethodPost, "same-site", "https://other.ashouri.xyz", http.StatusForbidden},
			{http.MethodPost, "", "https://evil.example", http.StatusForbidden},
		} {
			req, err := http.NewRequest(tc.method, server.URL+path+query, nil)
			require.NoError(t, err)
			req.SetBasicAuth("foo", "foo")
			if tc.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}

			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			resp.Body.Close()
			assert.Equal(t, tc.want, resp.StatusCode, "%s %s %+v", tc.method, path, tc)
		}
	}

	require.Len(t, store.BlogPosts, 1)
	assert.Equal(t, "foo", store.BlogPosts[0].Title)
}

func TestEditPageEscapesPost(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{{
		Name: "foo", Title: `The "best" post`, Content: "a &lt; b </textarea> c",
	}}}
	server := newTestServer(t, store, cache.New(nil, &sync.Mutex{}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/admin/post/edit/foo", nil)
	require.NoError(t, err)
	req.SetBasicAuth("foo", "foo")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Contains(t, string(body), `value="The &#34;best&#34; post"`)
	assert.Contains(t, string(body), "a &amp;lt; b &lt;/textarea&gt; c</textarea>")
}

type failingStore struct{ repository.MemoryPostStore }

func (*failingStore) Ping() error { return errors.New("secret detail") }
func (*failingStore) FetchBlogPosts() ([]*models.BlogPost, error) {
	return nil, errors.New("secret detail")
}

func TestDatabaseErrorsAreNotShown(t *testing.T) {
	t.Parallel()

	server := newTestServer(t, &failingStore{}, cache.New(nil, &sync.Mutex{}))
	defer server.Close()

	for _, path := range []string{"/", "/post/foo", "/healthz"} {
		resp, err := http.Get(server.URL + path)
		require.NoError(t, err)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode, path)
		assert.NotContains(t, string(body), "secret detail", path)
	}
}

func TestRebuildCacheKeepsPostsFormatted(t *testing.T) {
	t.Parallel()

	store := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{{Name: "foo", Title: "Foo", Content: "*hi*"}}}
	postCache := cache.New(nil, &sync.Mutex{})
	server := newTestServer(t, store, postCache)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/rebuildcache", nil)
	require.NoError(t, err)
	req.SetBasicAuth("foo", "foo")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, postCache.GetAll(), 1)
	assert.Equal(t, "Foo", postCache.GetAll()[0].TitleNonHTML)
	assert.Equal(t, "<p><em>hi</em></p>\n", postCache.GetAll()[0].Content)
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()

	server := newTestServer(t, &repository.MemoryPostStore{}, cache.New(nil, &sync.Mutex{}))
	defer server.Close()

	for path, restrictsScripts := range map[string]bool{"/": false, "/admin/post/new": true} {
		resp, err := http.Get(server.URL + path)
		require.NoError(t, err)
		resp.Body.Close()

		csp := resp.Header.Get("Content-Security-Policy")
		assert.Contains(t, csp, "frame-ancestors 'none'", path)
		assert.Equal(t, restrictsScripts, strings.Contains(csp, "script-src 'self'"), path)
		assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"), path)
	}
}

func newTestServer(t *testing.T, store repository.PostStore, cache *cache.Cache) *httptest.Server {
	t.Helper()
	return httptest.NewServer(handlers.NewServer("", handlers.NewApplication("foo", "foo", store, cache)).Handler)
}
