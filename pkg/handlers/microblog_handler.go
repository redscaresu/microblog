package handlers

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"io/fs"
	"log"
	"microblog/pkg/cache"
	"microblog/pkg/models"
	"microblog/pkg/repository"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	texttemplate "text/template"

	"github.com/google/uuid"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
)

var (
	//go:embed templates/*
	templates embed.FS
	//go:embed assets/*
	assets embed.FS
	md     goldmark.Markdown
)

func init() {
	md = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			goldmarkhtml.WithHardWraps(),
			goldmarkhtml.WithXHTML(),
			goldmarkhtml.WithUnsafe(),
		),
	)
}

var funcMap = texttemplate.FuncMap{
	"truncateChars": func(charCount int, s string) string {
		if len(s) <= charCount {
			return s
		}
		return s[:charCount] + "..."
	},
	"excerpt": func(charCount int, s string) string {
		plain := htmlTagPattern.ReplaceAllString(s, " ")
		plain = strings.Join(strings.Fields(stdhtml.UnescapeString(plain)), " ")
		return truncateRunes(charCount, plain)
	},
	"newsletterEnabled": func() bool {
		return os.Getenv(EmailOctopusScriptURL) != "" && os.Getenv(EmailOctopusFormID) != ""
	},
	"newsletterScriptURL": func() string {
		return os.Getenv(EmailOctopusScriptURL)
	},
	"newsletterFormID": func() string {
		return os.Getenv(EmailOctopusFormID)
	},
}

// internalError is shown to visitors; the cause is logged.
const internalError = "Internal server error"

var (
	htmlTagPattern = regexp.MustCompile(`<[^>]+>`)
	slugSeparators = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

const (
	EmailOctopusScriptURL = "EMAIL_OCTOPUS_SCRIPT_URL"
	EmailOctopusFormID    = "EMAIL_OCTOPUS_FORM_ID"
)

type Application struct {
	Auth      *Auth
	PostStore repository.PostStore
	Cache     *cache.Cache
}

type Auth struct {
	UserName string
	Password string
}

func truncateRunes(charCount int, s string) string {
	runes := []rune(s)
	if len(runes) <= charCount {
		return stdhtml.EscapeString(s)
	}
	return stdhtml.EscapeString(string(runes[:charCount])) + "..."
}

func NewApplication(userName, passWord string, postStore repository.PostStore, cache *cache.Cache) *Application {

	return &Application{
		Auth: &Auth{
			UserName: userName,
			Password: passWord,
		},
		PostStore: postStore,
		Cache:     cache,
	}
}

func RegisterRoutes(mux *http.ServeMux, app *Application) {

	//public endpoints
	assetFS, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assetFS))))
	mux.HandleFunc("/", app.Home)
	mux.HandleFunc("/post/{name}", app.GetBlogPostByName)
	mux.HandleFunc("/healthz", app.Healthz)

	// admin endpoints
	mux.HandleFunc("/admin/post/new", app.basicAuth(app.NewPostHandler))
	mux.HandleFunc("/admin/post/edit/{name}", app.basicAuth(app.EditPostHandler))

	// api endpoints
	mux.HandleFunc("/api/post/new", app.basicAuth(sameOriginPost(app.SubmitNewPost)))
	mux.HandleFunc("/api/post/edit", app.basicAuth(sameOriginPost(app.SubmitUpdatePostHandler)))
	mux.HandleFunc("/api/post/delete/{id}", app.basicAuth(sameOriginPost(app.DeletePostHandler)))

	mux.HandleFunc("/rebuildcache", app.basicAuth(app.RebuildCacheHandler))
}

func (app *Application) basicAuth(next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if ok {
			usernameHash := sha256.Sum256([]byte(username))
			passwordHash := sha256.Sum256([]byte(password))
			expectedUsernameHash := sha256.Sum256([]byte(app.Auth.UserName))
			expectedPasswordHash := sha256.Sum256([]byte(app.Auth.Password))

			usernameMatch := (subtle.ConstantTimeCompare(usernameHash[:], expectedUsernameHash[:]) == 1)
			passwordMatch := (subtle.ConstantTimeCompare(passwordHash[:], expectedPasswordHash[:]) == 1)

			if usernameMatch && passwordMatch {
				next.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("WWW-Authenticate", `Basic realm="restricted", charset="UTF-8"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}

// sameOriginPost guards state-changing endpoints against CSRF: browsers attach
// basic auth credentials to cross-site requests. The method is checked here, not
// in the route pattern, because other methods would fall through to "/".
func sameOriginPost(next http.HandlerFunc) http.HandlerFunc {
	protected := http.NewCrossOriginProtection().Handler(next)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		protected.ServeHTTP(w, r)
	}
}

func (app *Application) NewPostHandler(w http.ResponseWriter, r *http.Request) {
	tpl, err := texttemplate.ParseFS(templates, "templates/newpost.gohtml")
	if err != nil {
		log.Printf("Failed to load template: %v", err)
		http.Error(w, "Failed to load template", http.StatusInternalServerError)
		return
	}

	err = tpl.Execute(w, nil)
	if err != nil {
		log.Printf("Failed to render template: %v", err)
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		return
	}
}

func (app *Application) EditPostHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	if name == "" {
		http.Error(w, "Blog post name is required", http.StatusBadRequest)
		return
	}

	blog, err := app.PostStore.GetByName(name)
	if err != nil {
		log.Printf("Error getting post by name %s: %v", name, err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	tpl, err := texttemplate.ParseFS(templates, "templates/editpost.gohtml")
	if err != nil {
		log.Printf("Error parsing editpost.gohtml template: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	err = tpl.Execute(w, blog)
	if err != nil {
		log.Printf("Error executing editpost.gohtml template: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}
}

func (app *Application) Home(w http.ResponseWriter, r *http.Request) {
	tpl, err := texttemplate.New("home.gohtml").Funcs(funcMap).ParseFS(templates, "templates/home.gohtml")
	if err != nil {
		log.Printf("Error parsing home.gohtml template: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	blogPosts, err := app.posts()
	if err != nil {
		log.Printf("Error fetching blog posts: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	err = tpl.Execute(w, blogPosts)
	if err != nil {
		log.Printf("Error executing home.gohtml template: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}
}

func (app *Application) Healthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := app.PostStore.Ping(); err != nil {
		log.Printf("Health check failed: %v", err)
		http.Error(w, "unhealthy", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "ok")
}

func (app *Application) GetBlogPostByID(w http.ResponseWriter, r *http.Request) {

	queryParams := r.URL.Query()
	id := queryParams.Get("id")

	blog, err := app.PostStore.GetByID(uuid.MustParse(id))
	if err != nil {
		log.Printf("Error getting blog post by ID %s: %v", id, err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}
	resp, err := json.Marshal(blog)
	if err != nil {
		log.Printf("Error marshalling blog post ID %s: %v", id, err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	fmt.Fprint(w, string(resp))
}

func (app *Application) GetBlogPostByName(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	if name == "" {
		http.Error(w, "Blog post name is required", http.StatusBadRequest)
		return
	}

	blog, err := app.findPost(name)
	if errors.Is(err, repository.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("Error getting blog post %q: %v", name, err)
		http.Error(w, "Failed to load blog post", http.StatusInternalServerError)
		return
	}

	tpl, err := texttemplate.New("blogpost.gohtml").Funcs(funcMap).ParseFS(templates, "templates/blogpost.gohtml")
	if err != nil {
		log.Printf("Error parsing blogpost.gohtml template: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	err = tpl.Execute(w, blog)
	if err != nil {
		log.Printf("Error executing blogpost.gohtml template: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}
}

// posts returns every normalized post, newest first, hydrating the cache if it
// is empty.
func (app *Application) posts() ([]*models.BlogPost, error) {
	if cached := app.Cache.GetAll(); len(cached) > 0 {
		return cached, nil
	}

	stored, err := app.PostStore.FetchBlogPosts()
	if err != nil {
		return nil, err
	}
	posts := normalizeBlogPost(stored)
	app.Cache.Load(posts)
	return posts, nil
}

func (app *Application) findPost(name string) (*models.BlogPost, error) {
	posts, err := app.posts()
	if err != nil {
		return nil, err
	}
	for _, post := range posts {
		if post.Name == name {
			return post, nil
		}
	}
	return nil, repository.ErrNotFound
}

// slugify turns a title into the name used in the post's URL.
func slugify(title string) string {
	slug := strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(title))
	return strings.Trim(slugSeparators.ReplaceAllString(slug, "-"), "-")
}

func (app *Application) SubmitNewPost(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		http.Error(w, "Failed to parse form data", http.StatusBadRequest)
		return
	}

	title := r.FormValue("title")
	if title == "" {
		http.Error(w, "Title is empty", http.StatusBadRequest)
		return
	}

	content := r.FormValue("content")
	if content == "" {
		http.Error(w, "Content is empty", http.StatusBadRequest)
		return
	}

	name := slugify(title)
	if name == "" {
		http.Error(w, "Title needs at least one letter or number", http.StatusBadRequest)
		return
	}

	// ponytail: check then insert, add a unique index if there is ever more than one writer
	_, err = app.PostStore.GetByName(name)
	if err == nil {
		http.Error(w, "A post with this title already exists. Go back and change the title.", http.StatusConflict)
		return
	}
	if !errors.Is(err, repository.ErrNotFound) {
		log.Printf("Error checking for post %q: %v", name, err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	now := time.Now().UTC()
	newBlogPost := &models.BlogPost{
		ID:            uuid.New(),
		Name:          name,
		Title:         title,
		Content:       content,
		CreatedAt:     now,
		UpdatedAt:     now,
		FormattedDate: formattedDate(now),
	}

	err = app.PostStore.Create(newBlogPost)
	if err != nil {
		log.Printf("Error creating post: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}
	unNormalizedblogPosts, err := app.PostStore.FetchBlogPosts()
	if err != nil {
		http.Error(w, "unable to fetch blog posts", http.StatusInternalServerError)
		return
	}

	// inflate the cache with normalized posts
	normalizedBlogPosts := normalizeBlogPost(unNormalizedblogPosts)
	app.Cache.Load(normalizedBlogPosts)

	err = json.NewEncoder(w).Encode(newBlogPost)
	if err != nil {
		log.Printf("Error encoding new blog post: %v", err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	fmt.Fprintf(w, "Post submitted successfully!")
}

func (app *Application) SubmitUpdatePostHandler(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		log.Printf("Unable to parse form: %v", err)
		http.Error(w, "Unable to parse form", http.StatusBadRequest)
		return
	}

	id := r.FormValue("id")
	title := r.FormValue("title")
	content := r.FormValue("content")

	log.Printf("Updating Post - ID: %s, Title: %s, Content: %s\n", id, title, content)

	idUUID, err := uuid.Parse(id)
	if err != nil {
		log.Printf("Invalid ID for update: %s, error: %v", id, err)
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	now := time.Now().UTC()
	newBlogPost := &models.BlogPost{
		ID:        idUUID,
		Title:     title,
		Content:   content,
		UpdatedAt: now,
	}

	err = app.PostStore.Update(newBlogPost)
	if err != nil {
		log.Printf("Error updating post ID %s: %v", id, err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	unNormalizedblogPosts, err := app.PostStore.FetchBlogPosts()
	if err != nil {
		http.Error(w, "unable to fetch blog posts", http.StatusInternalServerError)
		return
	}

	// inflate the cache with normalized posts
	normalizedBlogPosts := normalizeBlogPost(unNormalizedblogPosts)
	app.Cache.Load(normalizedBlogPosts)
	fmt.Fprintf(w, "cache reloaded")
	fmt.Fprintf(w, "Post updated successfully!")
}

func (app *Application) DeletePostHandler(w http.ResponseWriter, r *http.Request) {

	id := r.PathValue("id")

	if id == "" {
		http.Error(w, "Blog post name is required", http.StatusBadRequest)
		return
	}

	idUUID, err := uuid.Parse(id)
	if err != nil {
		log.Printf("Invalid ID for delete: %s, error: %v", id, err)
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	err = app.PostStore.Delete(idUUID)
	if err != nil {
		log.Printf("Error deleting post ID %s: %v", id, err)
		http.Error(w, internalError, http.StatusInternalServerError)
		return
	}

	app.Cache.Invalidate()
	fmt.Fprintf(w, "Post deleted successfully!")
}

func (app *Application) RebuildCacheHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	allPosts, err := app.rebuildCache()
	if err != nil {
		http.Error(w, "Failed to rebuild cache: could not fetch posts", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Cache invalidated and rebuilt successfully with %d posts.\n", len(allPosts))
}

func (app *Application) rebuildCache() ([]*models.BlogPost, error) {
	app.Cache.Invalidate()
	log.Println("Cache invalidated.")

	allPosts, err := app.PostStore.FetchBlogPosts()
	if err != nil {
		log.Printf("Error fetching posts from store to rebuild cache: %v", err)
		return nil, err
	}

	app.Cache.Load(normalizeBlogPost(allPosts))
	log.Printf("Cache rebuilt successfully with %d posts.", len(allPosts))
	return allPosts, err
}

func normalizeBlogPost(unNormalizedBlogPosts []*models.BlogPost) []*models.BlogPost {

	normalizedBlogPosts := make([]*models.BlogPost, len(unNormalizedBlogPosts))

	for i := range unNormalizedBlogPosts {
		normalizedBlogPosts[i] = &models.BlogPost{
			ID:            unNormalizedBlogPosts[i].ID,
			Title:         unNormalizedBlogPosts[i].Title,
			TitleNonHTML:  unNormalizedBlogPosts[i].Title,
			Content:       unNormalizedBlogPosts[i].Content,
			Name:          unNormalizedBlogPosts[i].Name,
			CreatedAt:     unNormalizedBlogPosts[i].CreatedAt,
			UpdatedAt:     unNormalizedBlogPosts[i].UpdatedAt,
			FormattedDate: unNormalizedBlogPosts[i].FormattedDate,
		}
		var contentBuf bytes.Buffer
		if err := md.Convert([]byte(normalizedBlogPosts[i].Content), &contentBuf); err != nil {
			log.Printf("Error converting blog post content to HTML: %v\n", err)
		} else {
			normalizedBlogPosts[i].Content = contentBuf.String()
		}
		var titleBuf bytes.Buffer
		if err := md.Convert([]byte(normalizedBlogPosts[i].Title), &titleBuf); err != nil {
			log.Printf("Error converting blog post title to HTML: %v\n", err)
		} else {
			normalizedBlogPosts[i].Title = titleBuf.String()
		}
	}

	return normalizedBlogPosts
}

func formattedDate(now time.Time) string {
	return fmt.Sprintf("%s %d, %d", now.Month().String(), now.Day(), now.Year())
}

func RenderMarkdown(content string) string {
	var buf bytes.Buffer
	if err := md.Convert([]byte(content), &buf); err != nil {
		log.Printf("Error converting markdown to HTML: %v", err)
		return content
	}
	parsedContent := buf.String()

	log.Println("=== MARKDOWN DEBUG ====")
	log.Println("Input:", content)
	log.Println("Output:", parsedContent)
	log.Println("=======================")

	return parsedContent
}
