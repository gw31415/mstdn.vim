package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Status is a status of Mastodon. Raw is its JSON object as the server sent
// it; the other fields are what mstdn.vim shows of it.
type Status struct {
	Raw map[string]any

	ID          string
	URL         string
	CreatedAt   time.Time
	EditedAt    time.Time // zero when not edited
	InReplyToID string
	Author      Author
	Content     string // HTML
	SpoilerText string
	Sensitive   bool // the media are to be hidden
	Media       []Media
	Tags        []string
	// Counts.
	Replies, Reblogs, Favourites int
	// Of the user of the timeline.
	Favourited, Reblogged, Bookmarked bool
	// Reblog is the status reblogged (boosted) when this is a boost.
	Reblog *Status
}

// Author is the author of a status.
type Author struct {
	Username    string
	Acct        string // username@server, or username on the same server
	DisplayName string
}

// Media is an attachment of a status.
type Media struct {
	Type        string // image, gifv, video, audio, unknown
	URL         string
	PreviewURL  string
	Description string
	// The sizes in pixels of the original (URL) and of the preview
	// (PreviewURL), when the server tells them (meta); else 0.
	Width, Height               int
	PreviewWidth, PreviewHeight int
}

// ImageURL is the URL of the image to show of the media, to show it with
// needW x needH pixels: the preview when it has them (or the media is not
// an image: the preview of a video), else the image itself.
func (m Media) ImageURL(needW, needH int) string {
	if m.Type != "image" || m.URL == "" {
		return m.PreviewURL
	}
	// (A few pixels short do not show.)
	if m.PreviewURL != "" && m.PreviewWidth*20 >= needW*19 && m.PreviewHeight*20 >= needH*19 {
		return m.PreviewURL
	}
	return m.URL
}

// Size is the size of the image to lay out: the original, else the
// preview (the same shape); 0 when the server does not tell.
func (m Media) Size() (w, h int) {
	if m.Width > 0 && m.Height > 0 {
		return m.Width, m.Height
	}
	return m.PreviewWidth, m.PreviewHeight
}

// Target is the status the user acts on: the status reblogged of a boost,
// the status itself otherwise.
func (s *Status) Target() *Status {
	if s.Reblog != nil {
		return s.Reblog
	}
	return s
}

// HasTag says whether the status has the hashtag (case is ignored, as
// Mastodon does).
func (s *Status) HasTag(tag string) bool {
	for _, t := range s.Target().Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// CamelRaw is Raw with the keys of its top level in camelCase
// ({inReplyToId: ..., account: {display_name: ...}}), as mstdn.vim has
// always given it to Vim script.
func (s *Status) CamelRaw() map[string]any {
	m := make(map[string]any, len(s.Raw))
	for k, v := range s.Raw {
		m[camelCase(k)] = v
	}
	return m
}

func camelCase(s string) string {
	parts := strings.Split(s, "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int {
	f, _ := v.(float64)
	return int(f)
}

func parseTime(v any) time.Time {
	t, err := time.Parse(time.RFC3339Nano, str(v))
	if err != nil {
		return time.Time{}
	}
	return t
}

// ParseStatus makes a Status of a JSON object of Mastodon (decoded with
// encoding/json).
func ParseStatus(v any) (*Status, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("not a status: %.200v", v)
	}
	s := &Status{
		Raw:         m,
		ID:          str(m["id"]),
		URL:         str(m["url"]),
		CreatedAt:   parseTime(m["created_at"]),
		EditedAt:    parseTime(m["edited_at"]),
		InReplyToID: str(m["in_reply_to_id"]),
		Content:     str(m["content"]),
		SpoilerText: str(m["spoiler_text"]),
		Replies:     num(m["replies_count"]),
		Reblogs:     num(m["reblogs_count"]),
		Favourites:  num(m["favourites_count"]),
	}
	if s.ID == "" || s.CreatedAt.IsZero() {
		return nil, errors.New("not a status: no id or created_at")
	}
	if s.URL == "" {
		s.URL = str(m["uri"])
	}
	if a, ok := m["account"].(map[string]any); ok {
		s.Author = Author{Username: str(a["username"]), Acct: str(a["acct"]), DisplayName: str(a["display_name"])}
	}
	if media, ok := m["media_attachments"].([]any); ok {
		for _, x := range media {
			if a, ok := x.(map[string]any); ok {
				md := Media{
					Type: str(a["type"]), URL: str(a["url"]),
					PreviewURL: str(a["preview_url"]), Description: str(a["description"]),
				}
				if meta, ok := a["meta"].(map[string]any); ok {
					if o, ok := meta["original"].(map[string]any); ok {
						md.Width, md.Height = num(o["width"]), num(o["height"])
					}
					if sm, ok := meta["small"].(map[string]any); ok {
						md.PreviewWidth, md.PreviewHeight = num(sm["width"]), num(sm["height"])
					}
				}
				s.Media = append(s.Media, md)
			}
		}
	}
	if tags, ok := m["tags"].([]any); ok {
		for _, x := range tags {
			if t, ok := x.(map[string]any); ok {
				s.Tags = append(s.Tags, str(t["name"]))
			}
		}
	}
	s.Favourited, _ = m["favourited"].(bool)
	s.Reblogged, _ = m["reblogged"].(bool)
	s.Bookmarked, _ = m["bookmarked"].(bool)
	s.Sensitive, _ = m["sensitive"].(bool)
	if r, ok := m["reblog"].(map[string]any); ok {
		rs, err := ParseStatus(r)
		if err != nil {
			return nil, fmt.Errorf("reblog: %w", err)
		}
		s.Reblog = rs
	}
	return s, nil
}

// ParseStatusJSON parses a status.
func ParseStatusJSON(data []byte) (*Status, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return ParseStatus(v)
}

// ParseStatuses parses a list of statuses, or the error of the server.
func ParseStatuses(data []byte) ([]*Status, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("%w: %.200s", err, data)
	}
	if m, ok := v.(map[string]any); ok {
		if e, ok := m["error"]; ok {
			return nil, fmt.Errorf("%v", e)
		}
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("not a list of statuses: %.200s", data)
	}
	statuses := make([]*Status, 0, len(arr))
	for _, x := range arr {
		s, err := ParseStatus(x)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, s)
	}
	return statuses, nil
}

// WithTarget returns a copy of s whose target is t (t is s, or the status
// it reblogs, updated: favourited, say).
func (s *Status) WithTarget(t *Status) *Status {
	if s.Reblog == nil {
		return t
	}
	c := *s
	c.Reblog = t
	raw := make(map[string]any, len(s.Raw))
	for k, v := range s.Raw {
		raw[k] = v
	}
	raw["reblog"] = t.Raw
	c.Raw = raw
	return &c
}
