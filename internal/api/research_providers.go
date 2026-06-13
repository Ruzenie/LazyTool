package api

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type duckDuckGoHTMLProvider struct{ client *http.Client }
type bingHTMLProvider struct{ client *http.Client }
type wikipediaProvider struct {
	client   *http.Client
	endpoint string
	language string
}
type stackExchangeProvider struct {
	client   *http.Client
	endpoint string
	site     string
}
type hackerNewsAlgoliaProvider struct {
	client   *http.Client
	endpoint string
}
type semanticScholarProvider struct {
	client   *http.Client
	endpoint string
}
type openAlexProvider struct {
	client   *http.Client
	endpoint string
}
type crossrefProvider struct {
	client   *http.Client
	endpoint string
}
type europePMCProvider struct {
	client   *http.Client
	endpoint string
}
type gitLabProjectProvider struct {
	client   *http.Client
	endpoint string
}
type npmPackageProvider struct {
	client   *http.Client
	endpoint string
}
type cratesPackageProvider struct {
	client   *http.Client
	endpoint string
}
type mavenCentralProvider struct {
	client   *http.Client
	endpoint string
}

func (p duckDuckGoHTMLProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := "https://duckduckgo.com/html/?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("search status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	results := parseDuckDuckGoResults(string(data), limit)
	if len(results) == 0 {
		return nil, errors.New("no search results")
	}
	return results, nil
}
func (p duckDuckGoHTMLProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func (p bingHTMLProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := "https://www.bing.com/search?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("bing status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	results := parseBingHTMLResults(string(data), limit)
	if len(results) == 0 {
		return nil, errors.New("no bing results")
	}
	return results, nil
}
func (p bingHTMLProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func setResearchSearchHeaders(req *http.Request) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 (KHTML, like Gecko) LazyTool/0.1 Safari/537.36")
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,application/json;q=0.8,*/*;q=0.7")
	}
	if req.Header.Get("Accept-Language") == "" {
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	}
}
func parseBingHTMLResults(body string, limit int) []webSearchResult {
	results := []webSearchResult{}
	blockRe := regexp.MustCompile(`(?is)<li[^>]+class="[^"]*\bb_algo\b[^"]*"[^>]*>(.*?)</li>`)
	linkRe := regexp.MustCompile(`(?is)<h2[^>]*>\s*<a[^>]+href=("([^"]*)"|'([^']*)'|([^\s"'>]+))[^>]*>(.*?)</a>`)
	snippetRe := regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
	blocks := blockRe.FindAllStringSubmatch(body, -1)
	for _, block := range blocks {
		link := linkRe.FindStringSubmatch(block[1])
		if len(link) == 0 {
			continue
		}
		rawURL := html.UnescapeString(firstNonEmpty(link[2], link[3], link[4]))
		title := cleanHTMLText(link[5])
		if strings.HasPrefix(strings.ToLower(rawURL), "javascript:") || strings.Contains(rawURL, "bing.com/ck/a") {
			continue
		}
		snippet := ""
		if snippetMatch := snippetRe.FindStringSubmatch(block[1]); len(snippetMatch) > 0 {
			snippet = cleanHTMLText(snippetMatch[1])
		}
		rawURL = strings.TrimSpace(rawURL)
		if title == "" || rawURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: rawURL, Snippet: clampResearchText(snippet, 320)})
		if len(results) >= limit {
			break
		}
	}
	return results
}

type wikipediaSearchResponse struct {
	Query struct {
		Search []wikipediaSearchItem `json:"search"`
	} `json:"query"`
}
type wikipediaSearchItem struct {
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

func (p wikipediaProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	language := strings.ToLower(strings.TrimSpace(p.language))
	if language == "" {
		language = "en"
	}
	if endpoint == "" {
		endpoint = "https://" + language + ".wikipedia.org/w/api.php"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("action", "query")
	params.Set("format", "json")
	params.Set("list", "search")
	params.Set("srlimit", strconv.Itoa(limit))
	params.Set("srsearch", query)
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("wikipedia status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseWikipediaResults(data, language, limit)
}
func (p wikipediaProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseWikipediaResults(data []byte, language string, limit int) ([]webSearchResult, error) {
	var response wikipediaSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	language = strings.ToLower(strings.TrimSpace(language))
	if language == "" {
		language = "en"
	}
	results := []webSearchResult{}
	for _, item := range response.Query.Search {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		pathTitle := strings.ReplaceAll(title, " ", "_")
		resultURL := "https://" + language + ".wikipedia.org/wiki/" + url.PathEscape(pathTitle)
		results = append(results, webSearchResult{Title: title + " - Wikipedia", URL: resultURL, Snippet: clampResearchText(cleanHTMLText(item.Snippet), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no wikipedia results")
	}
	return results, nil
}

type stackExchangeSearchResponse struct {
	Items []stackExchangeSearchItem `json:"items"`
}
type stackExchangeSearchItem struct {
	Title       string   `json:"title"`
	Link        string   `json:"link"`
	Tags        []string `json:"tags"`
	Score       int      `json:"score"`
	AnswerCount int      `json:"answer_count"`
	IsAnswered  bool     `json:"is_answered"`
}

func (p stackExchangeProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.stackexchange.com/2.3/search/advanced"
	}
	site := strings.TrimSpace(p.site)
	if site == "" {
		site = "stackoverflow"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("order", "desc")
	params.Set("sort", "relevance")
	params.Set("site", site)
	params.Set("pagesize", strconv.Itoa(limit))
	params.Set("q", query)
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("stackexchange status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseStackExchangeResults(data, limit)
}
func (p stackExchangeProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseStackExchangeResults(data []byte, limit int) ([]webSearchResult, error) {
	var response stackExchangeSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Items {
		title := cleanHTMLText(item.Title)
		resultURL := strings.TrimSpace(item.Link)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if len(item.Tags) > 0 {
			details = append(details, "Tags: "+strings.Join(item.Tags, ", "))
		}
		if item.AnswerCount > 0 {
			details = append(details, fmt.Sprintf("Answers: %d", item.AnswerCount))
		}
		if item.Score != 0 {
			details = append(details, fmt.Sprintf("Score: %d", item.Score))
		}
		if item.IsAnswered {
			details = append(details, "Answered")
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no stackexchange results")
	}
	return results, nil
}

type hackerNewsAlgoliaResponse struct {
	Hits []hackerNewsAlgoliaHit `json:"hits"`
}
type hackerNewsAlgoliaHit struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	StoryTitle  string `json:"story_title"`
	StoryURL    string `json:"story_url"`
	ObjectID    string `json:"objectID"`
	Author      string `json:"author"`
	Points      int    `json:"points"`
	NumComments int    `json:"num_comments"`
}

func (p hackerNewsAlgoliaProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://hn.algolia.com/api/v1/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("tags", "story")
	params.Set("hitsPerPage", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("hackernews status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseHackerNewsAlgoliaResults(data, limit)
}
func (p hackerNewsAlgoliaProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseHackerNewsAlgoliaResults(data []byte, limit int) ([]webSearchResult, error) {
	var response hackerNewsAlgoliaResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Hits {
		title := firstNonEmpty(item.Title, item.StoryTitle)
		resultURL := firstNonEmpty(item.URL, item.StoryURL)
		if resultURL == "" && strings.TrimSpace(item.ObjectID) != "" {
			resultURL = "https://news.ycombinator.com/item?id=" + strings.TrimSpace(item.ObjectID)
		}
		title = cleanHTMLText(title)
		resultURL = strings.TrimSpace(resultURL)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{"Hacker News"}
		if item.Author != "" {
			details = append(details, "Author: "+item.Author)
		}
		if item.Points > 0 {
			details = append(details, fmt.Sprintf("Points: %d", item.Points))
		}
		if item.NumComments > 0 {
			details = append(details, fmt.Sprintf("Comments: %d", item.NumComments))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no hackernews results")
	}
	return results, nil
}

type semanticScholarResponse struct {
	Data []semanticScholarPaper `json:"data"`
}
type semanticScholarPaper struct {
	Title         string                  `json:"title"`
	URL           string                  `json:"url"`
	Abstract      string                  `json:"abstract"`
	Year          int                     `json:"year"`
	Venue         string                  `json:"venue"`
	CitationCount int                     `json:"citationCount"`
	Authors       []semanticScholarAuthor `json:"authors"`
}
type semanticScholarAuthor struct {
	Name string `json:"name"`
}

func (p semanticScholarProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.semanticscholar.org/graph/v1/paper/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("limit", strconv.Itoa(limit))
	params.Set("fields", "title,url,abstract,year,venue,citationCount,authors")
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("semantic_scholar status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseSemanticScholarResults(data, limit)
}
func (p semanticScholarProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseSemanticScholarResults(data []byte, limit int) ([]webSearchResult, error) {
	var response semanticScholarResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Data {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if item.Year > 0 {
			details = append(details, strconv.Itoa(item.Year))
		}
		if venue := strings.TrimSpace(item.Venue); venue != "" {
			details = append(details, venue)
		}
		if item.CitationCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.CitationCount))
		}
		authors := []string{}
		for _, author := range item.Authors {
			if name := strings.TrimSpace(author.Name); name != "" {
				authors = append(authors, name)
			}
			if len(authors) >= 3 {
				break
			}
		}
		if len(authors) > 0 {
			details = append(details, "Authors: "+strings.Join(authors, ", "))
		}
		if abstract := strings.TrimSpace(item.Abstract); abstract != "" {
			details = append(details, abstract)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no semantic scholar results")
	}
	return results, nil
}

type openAlexResponse struct {
	Results []openAlexWork `json:"results"`
}
type openAlexWork struct {
	ID                    string           `json:"id"`
	DisplayName           string           `json:"display_name"`
	DOI                   string           `json:"doi"`
	PublicationYear       int              `json:"publication_year"`
	CitedByCount          int              `json:"cited_by_count"`
	AbstractInvertedIndex map[string][]int `json:"abstract_inverted_index"`
	PrimaryLocation       struct {
		Source struct {
			DisplayName string `json:"display_name"`
		} `json:"source"`
	} `json:"primary_location"`
	Authorships []struct {
		Author struct {
			DisplayName string `json:"display_name"`
		} `json:"author"`
	} `json:"authorships"`
}

func (p openAlexProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.openalex.org/works"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("search", query)
	params.Set("per-page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openalex status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 3_000_000))
	if err != nil {
		return nil, err
	}
	return parseOpenAlexResults(data, limit)
}
func (p openAlexProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseOpenAlexResults(data []byte, limit int) ([]webSearchResult, error) {
	var response openAlexResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Results {
		title := strings.TrimSpace(item.DisplayName)
		resultURL := firstNonEmpty(strings.TrimSpace(item.DOI), strings.TrimSpace(item.ID))
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if item.PublicationYear > 0 {
			details = append(details, strconv.Itoa(item.PublicationYear))
		}
		if venue := strings.TrimSpace(item.PrimaryLocation.Source.DisplayName); venue != "" {
			details = append(details, venue)
		}
		if item.CitedByCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.CitedByCount))
		}
		authors := []string{}
		for _, authorship := range item.Authorships {
			if name := strings.TrimSpace(authorship.Author.DisplayName); name != "" {
				authors = append(authors, name)
			}
			if len(authors) >= 3 {
				break
			}
		}
		if len(authors) > 0 {
			details = append(details, "Authors: "+strings.Join(authors, ", "))
		}
		if abstract := openAlexAbstractText(item.AbstractInvertedIndex); abstract != "" {
			details = append(details, abstract)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no openalex results")
	}
	return results, nil
}
func openAlexAbstractText(index map[string][]int) string {
	if len(index) == 0 {
		return ""
	}
	words := map[int]string{}
	maxPosition := -1
	for word, positions := range index {
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}
		for _, position := range positions {
			if position < 0 {
				continue
			}
			words[position] = word
			if position > maxPosition {
				maxPosition = position
			}
		}
	}
	if maxPosition < 0 {
		return ""
	}
	out := []string{}
	for position := 0; position <= maxPosition && len(out) < 80; position++ {
		if word := words[position]; word != "" {
			out = append(out, word)
		}
	}
	return strings.Join(out, " ")
}

type crossrefResponse struct {
	Message struct {
		Items []crossrefWork `json:"items"`
	} `json:"message"`
}
type crossrefWork struct {
	Title               []string     `json:"title"`
	URL                 string       `json:"URL"`
	DOI                 string       `json:"DOI"`
	ContainerTitle      []string     `json:"container-title"`
	IsReferencedByCount int          `json:"is-referenced-by-count"`
	PublishedPrint      crossrefDate `json:"published-print"`
	PublishedOnline     crossrefDate `json:"published-online"`
	Published           crossrefDate `json:"published"`
	Author              []struct {
		Given  string `json:"given"`
		Family string `json:"family"`
	} `json:"author"`
}
type crossrefDate struct {
	DateParts [][]int `json:"date-parts"`
}

func (p crossrefProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.crossref.org/works"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("rows", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("crossref status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 3_000_000))
	if err != nil {
		return nil, err
	}
	return parseCrossrefResults(data, limit)
}
func (p crossrefProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseCrossrefResults(data []byte, limit int) ([]webSearchResult, error) {
	var response crossrefResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Message.Items {
		title := firstTrimmedString(item.Title)
		resultURL := firstNonEmpty(strings.TrimSpace(item.URL), doiURL(item.DOI))
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if year := firstCrossrefYear(item.PublishedOnline, item.PublishedPrint, item.Published); year > 0 {
			details = append(details, strconv.Itoa(year))
		}
		if venue := firstTrimmedString(item.ContainerTitle); venue != "" {
			details = append(details, venue)
		}
		if item.IsReferencedByCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.IsReferencedByCount))
		}
		authors := []string{}
		for _, author := range item.Author {
			name := strings.TrimSpace(strings.TrimSpace(author.Given) + " " + strings.TrimSpace(author.Family))
			if name != "" {
				authors = append(authors, name)
			}
			if len(authors) >= 3 {
				break
			}
		}
		if len(authors) > 0 {
			details = append(details, "Authors: "+strings.Join(authors, ", "))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no crossref results")
	}
	return results, nil
}
func firstCrossrefYear(dates ...crossrefDate) int {
	for _, date := range dates {
		for _, parts := range date.DateParts {
			if len(parts) > 0 && parts[0] > 0 {
				return parts[0]
			}
		}
	}
	return 0
}

type europePMCResponse struct {
	ResultList struct {
		Results []europePMCItem `json:"result"`
	} `json:"resultList"`
}
type europePMCItem struct {
	Title        string `json:"title"`
	DOI          string `json:"doi"`
	PMID         string `json:"pmid"`
	PMCID        string `json:"pmcid"`
	JournalTitle string `json:"journalTitle"`
	PubYear      string `json:"pubYear"`
	AuthorString string `json:"authorString"`
	AbstractText string `json:"abstractText"`
	CitedByCount int    `json:"citedByCount"`
}

func (p europePMCProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://www.ebi.ac.uk/europepmc/webservices/rest/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("format", "json")
	params.Set("pageSize", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pubmed status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 3_000_000))
	if err != nil {
		return nil, err
	}
	return parseEuropePMCResults(data, limit)
}
func (p europePMCProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseEuropePMCResults(data []byte, limit int) ([]webSearchResult, error) {
	var response europePMCResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.ResultList.Results {
		title := strings.TrimSpace(item.Title)
		resultURL := europePMCURL(item)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if year := strings.TrimSpace(item.PubYear); year != "" {
			details = append(details, year)
		}
		if journal := strings.TrimSpace(item.JournalTitle); journal != "" {
			details = append(details, journal)
		}
		if item.CitedByCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.CitedByCount))
		}
		if authors := strings.TrimSpace(item.AuthorString); authors != "" {
			details = append(details, "Authors: "+authors)
		}
		if abstract := cleanHTMLText(item.AbstractText); abstract != "" {
			details = append(details, abstract)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no pubmed results")
	}
	return results, nil
}
func (p gitLabProjectProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://gitlab.com/api/v4/projects"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("search", query)
	params.Set("order_by", "stars")
	params.Set("sort", "desc")
	params.Set("per_page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("gitlab status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseGitLabProjectResults(data, limit)
}
func (p gitLabProjectProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseGitLabProjectResults(data []byte, limit int) ([]webSearchResult, error) {
	var response []gitLabProject
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response {
		title := strings.TrimSpace(item.NameWithNamespace)
		resultURL := strings.TrimSpace(item.WebURL)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if description := strings.TrimSpace(item.Description); description != "" {
			details = append(details, description)
		}
		if item.StarCount > 0 {
			details = append(details, fmt.Sprintf("Stars: %d", item.StarCount))
		}
		if last := strings.TrimSpace(item.LastActivityAt); last != "" {
			details = append(details, "Updated: "+last)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no gitlab results")
	}
	return results, nil
}

type npmSearchResponse struct {
	Objects []npmSearchObject `json:"objects"`
}

func (p npmPackageProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://registry.npmjs.org/-/v1/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("text", query)
	params.Set("size", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("npm status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseNPMPackageResults(data, limit)
}
func (p npmPackageProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseNPMPackageResults(data []byte, limit int) ([]webSearchResult, error) {
	var response npmSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Objects {
		name := strings.TrimSpace(item.Package.Name)
		resultURL := firstNonEmpty(strings.TrimSpace(item.Package.Links.NPM), "https://www.npmjs.com/package/"+url.PathEscape(name))
		if name == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if description := strings.TrimSpace(item.Package.Description); description != "" {
			details = append(details, description)
		}
		if version := strings.TrimSpace(item.Package.Version); version != "" {
			details = append(details, "Version: "+version)
		}
		if repository := strings.TrimSpace(item.Package.Links.Repository); repository != "" {
			details = append(details, "Repo: "+repository)
		}
		if item.Score.Final > 0 {
			details = append(details, fmt.Sprintf("Score: %.2f", item.Score.Final))
		}
		results = append(results, webSearchResult{Title: name, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no npm results")
	}
	return results, nil
}

type cratesSearchResponse struct {
	Crates []cratesSearchItem `json:"crates"`
}
type cratesSearchItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Documentation   string `json:"documentation"`
	Repository      string `json:"repository"`
	MaxVersion      string `json:"max_version"`
	Downloads       int    `json:"downloads"`
	RecentDownloads int    `json:"recent_downloads"`
}

func (p cratesPackageProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://crates.io/api/v1/crates"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", query)
	params.Set("per_page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("crates status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseCratesPackageResults(data, limit)
}
func (p cratesPackageProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseCratesPackageResults(data []byte, limit int) ([]webSearchResult, error) {
	var response cratesSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Crates {
		name := firstNonEmpty(strings.TrimSpace(item.Name), strings.TrimSpace(item.ID))
		resultURL := "https://crates.io/crates/" + url.PathEscape(name)
		if name == "" {
			continue
		}
		details := []string{}
		if description := strings.TrimSpace(item.Description); description != "" {
			details = append(details, description)
		}
		if version := strings.TrimSpace(item.MaxVersion); version != "" {
			details = append(details, "Version: "+version)
		}
		if item.Downloads > 0 {
			details = append(details, fmt.Sprintf("Downloads: %d", item.Downloads))
		}
		if docs := strings.TrimSpace(item.Documentation); docs != "" {
			details = append(details, "Docs: "+docs)
		}
		if repo := strings.TrimSpace(item.Repository); repo != "" {
			details = append(details, "Repo: "+repo)
		}
		results = append(results, webSearchResult{Title: name, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no crates results")
	}
	return results, nil
}

type mavenCentralResponse struct {
	Response struct {
		Docs []mavenCentralDoc `json:"docs"`
	} `json:"response"`
}

func (p mavenCentralProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://search.maven.org/solrsearch/select"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", query)
	params.Set("rows", strconv.Itoa(limit))
	params.Set("wt", "json")
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("maven status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseMavenCentralResults(data, limit)
}
func (p mavenCentralProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseMavenCentralResults(data []byte, limit int) ([]webSearchResult, error) {
	var response mavenCentralResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Response.Docs {
		artifactID := strings.TrimSpace(item.ArtifactID)
		groupID := strings.TrimSpace(item.GroupID)
		title := firstNonEmpty(strings.TrimSpace(item.ID), strings.TrimSpace(groupID+"."+artifactID))
		if title == "" {
			continue
		}
		resultURL := "https://central.sonatype.com/artifact/" + url.PathEscape(groupID) + "/" + url.PathEscape(artifactID)
		details := []string{}
		if version := strings.TrimSpace(item.LatestVersion); version != "" {
			details = append(details, "Version: "+version)
		}
		if packaging := strings.TrimSpace(item.Packaging); packaging != "" {
			details = append(details, "Packaging: "+packaging)
		}
		if item.Timestamp > 0 {
			details = append(details, "Updated: "+time.UnixMilli(item.Timestamp).UTC().Format("2006-01-02"))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no maven results")
	}
	return results, nil
}

type arxivAtomProvider struct {
	client   *http.Client
	endpoint string
}

func (p arxivAtomProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	cleanQuery := cleanArxivSearchQuery(query)
	if cleanQuery == "" {
		return nil, errors.New("empty arxiv query")
	}
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "https://export.arxiv.org/api/query"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("search_query", "all:"+cleanQuery)
	params.Set("start", "0")
	params.Set("max_results", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("arxiv status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseArxivAtomResults(data, limit)
}
func (p arxivAtomProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseArxivAtomResults(data []byte, limit int) ([]webSearchResult, error) {
	var feed arxivFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, entry := range feed.Entries {
		title := normalizeAtomText(entry.Title)
		resultURL := firstNonEmpty(arxivEntryAbsURL(entry), strings.TrimSpace(entry.ID))
		if title == "" || resultURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(normalizeAtomText(entry.Summary), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no arxiv results")
	}
	return results, nil
}

type githubRepositoryProvider struct {
	client   *http.Client
	endpoint string
}
type githubRepositorySearchResponse struct {
	Items []githubRepositoryItem `json:"items"`
}
type githubRepositoryItem struct {
	FullName        string `json:"full_name"`
	HTMLURL         string `json:"html_url"`
	Description     string `json:"description"`
	Language        string `json:"language"`
	StargazersCount int    `json:"stargazers_count"`
}

func (p githubRepositoryProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	cleanQuery := cleanGitHubSearchQuery(query)
	if cleanQuery == "" {
		return nil, errors.New("empty github query")
	}
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "https://api.github.com/search/repositories"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", cleanQuery+" in:name,description,readme")
	params.Set("sort", "stars")
	params.Set("order", "desc")
	params.Set("per_page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseGitHubRepositoryResults(data, limit)
}
func (p githubRepositoryProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseGitHubRepositoryResults(data []byte, limit int) ([]webSearchResult, error) {
	var response githubRepositorySearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Items {
		title := strings.TrimSpace(item.FullName)
		resultURL := strings.TrimSpace(item.HTMLURL)
		if title == "" || resultURL == "" {
			continue
		}
		snippetParts := []string{}
		if description := strings.TrimSpace(item.Description); description != "" {
			snippetParts = append(snippetParts, description)
		}
		if item.Language != "" {
			snippetParts = append(snippetParts, "Language: "+item.Language)
		}
		if item.StargazersCount > 0 {
			snippetParts = append(snippetParts, fmt.Sprintf("Stars: %d", item.StargazersCount))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(snippetParts, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no github results")
	}
	return results, nil
}

type searxNGProvider struct {
	client   *http.Client
	endpoint string
}
type searxNGResponse struct {
	Results []searxNGResult `json:"results"`
}

func (p searxNGProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		return nil, errors.New("empty searxng endpoint")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", query)
	params.Set("format", "json")
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("searxng status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseSearxNGResults(data, limit)
}
func (p searxNGProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
func parseSearxNGResults(data []byte, limit int) ([]webSearchResult, error) {
	var response searxNGResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Results {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		snippet := strings.TrimSpace(item.Content)
		if item.Engine != "" {
			snippet = strings.TrimSpace(snippet + " | Engine: " + item.Engine)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(snippet, 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no searxng results")
	}
	return results, nil
}

type braveSearchAPIProvider struct {
	client *http.Client
	apiKey string
}
type braveSearchResponse struct {
	Web struct {
		Results []braveSearchResult `json:"results"`
	} `json:"web"`
}

func (p braveSearchAPIProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	if apiKey == "" {
		return nil, errors.New("missing brave api key")
	}
	parsed, _ := url.Parse("https://api.search.brave.com/res/v1/web/search")
	params := parsed.Query()
	params.Set("q", query)
	params.Set("count", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", apiKey)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("brave status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseBraveSearchResults(data, limit)
}
func (p braveSearchAPIProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

type serpAPISearchProvider struct {
	client *http.Client
	apiKey string
}
type serpAPIResponse struct {
	OrganicResults []serpAPIResult `json:"organic_results"`
}

func (p serpAPISearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	if apiKey == "" {
		return nil, errors.New("missing serpapi key")
	}
	parsed, _ := url.Parse("https://serpapi.com/search.json")
	params := parsed.Query()
	params.Set("engine", "google")
	params.Set("q", query)
	params.Set("num", strconv.Itoa(limit))
	params.Set("api_key", apiKey)
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("serpapi status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseSerpAPIResults(data, limit)
}
func (p serpAPISearchProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

type googleCustomSearchProvider struct {
	client *http.Client
	apiKey string
	cx     string
}
type googleCustomSearchResponse struct {
	Items []googleCustomSearchItem `json:"items"`
}
type googleCustomSearchItem struct {
	Title   string `json:"title"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
}

func (p googleCustomSearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	cx := strings.TrimSpace(p.cx)
	if apiKey == "" || cx == "" {
		return nil, errors.New("missing google custom search config")
	}
	parsed, _ := url.Parse("https://www.googleapis.com/customsearch/v1")
	params := parsed.Query()
	params.Set("key", apiKey)
	params.Set("cx", cx)
	params.Set("q", query)
	params.Set("num", strconv.Itoa(min(limit, 10)))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("google_cse status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseGoogleCustomSearchResults(data, limit)
}
func (p googleCustomSearchProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}
