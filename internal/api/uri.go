package api

import (
	"fmt"
	"net/url"
	"strings"
)

// Stream is what the streaming API is subscribed to for a timeline.
type Stream struct {
	Stream string `json:"stream"`
	Tag    string `json:"tag,omitempty"`
	List   string `json:"list,omitempty"`
}

// Source is where a timeline comes from: its stream of the streaming API and
// its endpoint of the REST API.
type Source struct {
	Stream Stream
	// Path and Query of the REST API.
	Path  string
	Query url.Values
}

// URI is a parsed mstdn://username@server/... buffer name.
type URI struct {
	User     string // username@server
	Source Source
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func publicTimeline(onlyMedia bool, mode string) Source {
	local, remote := mode == "local", mode == "remote"
	stream := "public"
	if local {
		stream += ":local"
	} else if remote {
		stream += ":remote"
	}
	if onlyMedia {
		stream += ":media"
	}
	return Source{
		Stream: Stream{Stream: stream},
		Path:   "/api/v1/timelines/public",
		Query: url.Values{
			"local":      {boolString(local)},
			"only_media": {boolString(onlyMedia)},
			"remote":     {boolString(remote)},
		},
	}
}

func hashtagTimeline(local bool, tag string) Source {
	stream := "hashtag"
	if local {
		stream += ":local"
	}
	return Source{
		Stream: Stream{Stream: stream, Tag: tag},
		Path:   "/api/v1/timelines/tag/" + url.PathEscape(tag),
		Query:  url.Values{"local": {boolString(local)}},
	}
}

func homeTimeline() Source {
	return Source{Stream: Stream{Stream: "user"}, Path: "/api/v1/timelines/home"}
}

// ParseURI parses a buffer name:
//
//	mstdn://user@example.com/home
//	mstdn://user@example.com/public
//	mstdn://user@example.com/public/media
//	mstdn://user@example.com/public/tag/:hashtag
//	mstdn://user@example.com/local
//	mstdn://user@example.com/local/media
//	mstdn://user@example.com/local/tag/:hashtag
//	mstdn://user@example.com/remote
//	mstdn://user@example.com/remote/media
func ParseURI(uri string) (URI, error) {
	rest, ok := strings.CutPrefix(uri, "mstdn://")
	if !ok {
		return URI{}, fmt.Errorf("parse error: %q is not mstdn://", uri)
	}
	parts := strings.Split(rest, "/")
	user := parts[0]
	if _, _, err := ParseUser(user); err != nil {
		return URI{}, err
	}
	at := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	var src *Source
	set := func(t Source) { src = &t }
	switch at(1) {
	case "public", "local":
		mode := ""
		if at(1) == "local" {
			mode = "local"
		}
		switch at(2) {
		case "tag":
			if at(3) != "" && len(parts) == 4 {
				set(hashtagTimeline(mode == "local", at(3)))
			}
		case "media":
			if len(parts) == 3 {
				set(publicTimeline(true, mode))
			}
		case "":
			if len(parts) <= 3 {
				set(publicTimeline(false, mode))
			}
		}
	case "remote":
		switch at(2) {
		case "media":
			if len(parts) == 3 {
				set(publicTimeline(true, "remote"))
			}
		case "":
			if len(parts) <= 3 {
				set(publicTimeline(false, "remote"))
			}
		}
	case "home":
		if len(parts) <= 3 && at(2) == "" {
			set(homeTimeline())
		}
	}
	if src == nil {
		return URI{}, fmt.Errorf("method %q is unimplemented", strings.Join(parts[1:], "/"))
	}
	return URI{User: user, Source: *src}, nil
}
