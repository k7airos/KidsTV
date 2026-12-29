package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const clientAuthBase = `MediaBrowser Client="KidsTV", Device="KidsTV-Engine", DeviceId="kidstv-companion-engine", Version="0.1.0"`

// Client talks to a user-operated Jellyfin server purely via REST HTTP API.
type Client struct {
	baseURL     string
	username    string
	password    string
	mediaRoot   string
	mediaPrefix string
	httpClient  *http.Client

	mu     sync.RWMutex
	userID string
	token  string
}

type Library struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CollectionType string `json:"collection_type,omitempty"`
	ImageURL       string `json:"image_url,omitempty"`
}

type Folder struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type Episode struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Path         string  `json:"path,omitempty"`
	HostPath     string  `json:"-"`
	DurationSec  float64 `json:"duration_sec"`
	Played       bool    `json:"played"`
	StreamURL    string  `json:"stream_url"`
	ImageURL     string  `json:"image_url,omitempty"`
}

func NewClient(baseURL, username, password, preToken, preUserID, mediaRoot, mediaPrefix string) *Client {
	return &Client{
		baseURL:     strings.TrimRight(baseURL, "/"),
		username:    username,
		password:    password,
		mediaRoot:   strings.TrimRight(mediaRoot, "/"),
		mediaPrefix: strings.TrimRight(mediaPrefix, "/"),
		httpClient:  &http.Client{Timeout: 12 * time.Second},
		token:       preToken,
		userID:      preUserID,
	}
}

func (c *Client) ensureAuth(ctx context.Context) (string, string, error) {
	c.mu.RLock()
	uid, tok := c.userID, c.token
	c.mu.RUnlock()
	if uid != "" && tok != "" {
		return uid, tok, nil
	}
	return c.authenticate(ctx)
}

func (c *Client) authenticate(ctx context.Context) (string, string, error) {
	body, _ := json.Marshal(map[string]string{
		"Username": c.username,
		"Pw":       c.password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/Users/AuthenticateByName", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", clientAuthBase)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("jellyfin authenticate: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", "", fmt.Errorf("jellyfin auth status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var out struct {
		AccessToken string `json:"AccessToken"`
		User        struct {
			ID string `json:"Id"`
		} `json:"User"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", fmt.Errorf("jellyfin auth decode: %w", err)
	}
	if out.AccessToken == "" || out.User.ID == "" {
		return "", "", fmt.Errorf("jellyfin auth returned empty token or user id")
	}
	c.mu.Lock()
	c.token = out.AccessToken
	c.userID = out.User.ID
	c.mu.Unlock()
	return out.User.ID, out.AccessToken, nil
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, payload interface{}, out interface{}) error {
	for attempt := 0; attempt < 2; attempt++ {
		uid, tok, err := c.ensureAuth(ctx)
		if err != nil {
			return err
		}
		target := strings.ReplaceAll(endpoint, "{userId}", url.PathEscape(uid))
		var bodyReader io.Reader
		if payload != nil {
			b, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			bodyReader = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+target, bodyReader)
		if err != nil {
			return err
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", fmt.Sprintf(`%s, Token="%s"`, clientAuthBase, tok))

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 && c.username != "" {
			resp.Body.Close()
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return fmt.Errorf("jellyfin %s %s -> %d: %s", method, target, resp.StatusCode, strings.TrimSpace(string(msg)))
		}
		if out != nil && resp.StatusCode != http.StatusNoContent {
			return json.NewDecoder(resp.Body).Decode(out)
		}
		return nil
	}
	return fmt.Errorf("jellyfin auth retry exhausted")
}

// GetLibraries lists user views ordered by child age progression (S1->L0->S2->L1->S3->L2->L3).
func (c *Client) GetLibraries(ctx context.Context) ([]Library, error) {
	var resp struct {
		Items []struct {
			ID             string            `json:"Id"`
			Name           string            `json:"Name"`
			CollectionType string            `json:"CollectionType"`
			ImageTags      map[string]string `json:"ImageTags"`
		} `json:"Items"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/Users/{userId}/Views", nil, &resp); err != nil {
		return nil, err
	}
	_, tok, _ := c.ensureAuth(ctx)
	libs := make([]Library, 0, len(resp.Items))
	for _, it := range resp.Items {
		libs = append(libs, Library{
			ID:             it.ID,
			Name:           it.Name,
			CollectionType: it.CollectionType,
			ImageURL:       c.imageURL(it.ID, it.ImageTags["Primary"], tok),
		})
	}
	sort.SliceStable(libs, func(i, j int) bool {
		return ageRank(libs[i].Name) < ageRank(libs[j].Name)
	})
	return libs, nil
}

// GetFolders lists child folders (e.g. Week 01, Week 02...) inside a library.
func (c *Client) GetFolders(ctx context.Context, parentID string) ([]Folder, error) {
	q := url.Values{}
	q.Set("ParentId", parentID)
	q.Set("Fields", "Path")
	q.Set("SortBy", "SortName")
	q.Set("SortOrder", "Ascending")

	var resp struct {
		Items []struct {
			ID        string            `json:"Id"`
			Name      string            `json:"Name"`
			Type      string            `json:"Type"`
			Path      string            `json:"Path"`
			ImageTags map[string]string `json:"ImageTags"`
		} `json:"Items"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/Users/{userId}/Items?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	_, tok, _ := c.ensureAuth(ctx)
	folders := make([]Folder, 0, len(resp.Items))
	for _, it := range resp.Items {
		if it.Type != "Folder" && it.Type != "CollectionFolder" && it.Type != "Series" && it.Type != "Season" {
			continue
		}
		folders = append(folders, Folder{
			ID:       it.ID,
			Name:     it.Name,
			Path:     it.Path,
			ImageURL: c.imageURL(it.ID, it.ImageTags["Primary"], tok),
		})
	}
	return folders, nil
}

// GetEpisodes lists playable video items inside a folder.
func (c *Client) GetEpisodes(ctx context.Context, parentID string) ([]Episode, error) {
	q := url.Values{}
	q.Set("ParentId", parentID)
	q.Set("Fields", "Path,RunTimeTicks,UserData")
	q.Set("SortBy", "SortName")
	q.Set("SortOrder", "Ascending")

	var resp struct {
		Items []struct {
			ID           string            `json:"Id"`
			Name         string            `json:"Name"`
			Type         string            `json:"Type"`
			Path         string            `json:"Path"`
			RunTimeTicks int64             `json:"RunTimeTicks"`
			ImageTags    map[string]string `json:"ImageTags"`
			UserData     struct {
				Played bool `json:"Played"`
			} `json:"UserData"`
		} `json:"Items"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/Users/{userId}/Items?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	_, tok, _ := c.ensureAuth(ctx)
	eps := make([]Episode, 0, len(resp.Items))
	for _, it := range resp.Items {
		if it.Type != "Video" && it.Type != "Episode" && it.Type != "Movie" {
			continue
		}
		eps = append(eps, Episode{
			ID:          it.ID,
			Name:        it.Name,
			Path:        it.Path,
			HostPath:    c.MapToHostPath(it.Path),
			DurationSec: float64(it.RunTimeTicks) / 1e7,
			Played:      it.UserData.Played,
			StreamURL:   fmt.Sprintf("%s/Videos/%s/stream?static=true&api_key=%s", c.baseURL, url.PathEscape(it.ID), url.QueryEscape(tok)),
			ImageURL:    c.imageURL(it.ID, it.ImageTags["Primary"], tok),
		})
	}
	return eps, nil
}

// GetEpisodeByID retrieves a single episode's metadata and mapped host path.
func (c *Client) GetEpisodeByID(ctx context.Context, itemID string) (*Episode, error) {
	var it struct {
		ID           string            `json:"Id"`
		Name         string            `json:"Name"`
		Path         string            `json:"Path"`
		RunTimeTicks int64             `json:"RunTimeTicks"`
		ImageTags    map[string]string `json:"ImageTags"`
		UserData     struct {
			Played bool `json:"Played"`
		} `json:"UserData"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/Users/{userId}/Items/"+url.PathEscape(itemID), nil, &it); err != nil {
		return nil, err
	}
	_, tok, _ := c.ensureAuth(ctx)
	return &Episode{
		ID:          it.ID,
		Name:        it.Name,
		Path:        it.Path,
		HostPath:    c.MapToHostPath(it.Path),
		DurationSec: float64(it.RunTimeTicks) / 1e7,
		Played:      it.UserData.Played,
		StreamURL:   fmt.Sprintf("%s/Videos/%s/stream?static=true&api_key=%s", c.baseURL, url.PathEscape(it.ID), url.QueryEscape(tok)),
		ImageURL:    c.imageURL(it.ID, it.ImageTags["Primary"], tok),
	}, nil
}

// MarkPlayed reports completion back to Jellyfin so watch status stays in sync.
func (c *Client) MarkPlayed(ctx context.Context, itemID string, positionSec float64) error {
	if itemID == "" {
		return nil
	}
	ticks := int64(positionSec * 1e7)
	_ = c.doJSON(ctx, http.MethodPost, "/Sessions/Playing/Stopped", map[string]interface{}{
		"ItemId":        itemID,
		"PositionTicks": ticks,
		"Failed":        false,
	}, nil)
	return c.doJSON(ctx, http.MethodPost, "/Users/{userId}/PlayedItems/"+url.PathEscape(itemID), nil, nil)
}

// MapToHostPath converts a Jellyfin container path into the companion engine's local path.
func (c *Client) MapToHostPath(jellyfinPath string) string {
	if jellyfinPath == "" {
		return ""
	}
	if c.mediaRoot == "" {
		return jellyfinPath
	}
	if c.mediaPrefix != "" && strings.HasPrefix(jellyfinPath, c.mediaPrefix) {
		rel := strings.TrimPrefix(jellyfinPath, c.mediaPrefix)
		rel = strings.TrimLeft(rel, "/")
		return filepath.Join(c.mediaRoot, filepath.FromSlash(rel))
	}
	return jellyfinPath
}

func (c *Client) imageURL(itemID, tag, token string) string {
	if itemID == "" || tag == "" {
		return ""
	}
	return fmt.Sprintf("%s/Items/%s/Images/Primary?maxWidth=480&tag=%s&api_key=%s",
		c.baseURL, url.PathEscape(itemID), url.QueryEscape(tag), url.QueryEscape(token))
}

func ageRank(name string) int {
	upper := strings.ToUpper(name)
	order := []string{"S1", "L0", "S2", "L1", "S3", "L2", "L3"}
	for idx, tag := range order {
		if strings.Contains(upper, tag) {
			return idx
		}
	}
	return 100
}
