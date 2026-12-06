package protocol

import (
	"fmt"
	"net/url"
	"strings"
)

const DefaultViewerBase = "https://ttybeam.pages.dev"

type Links struct {
	ReadOnly string
	Writable string
}

// BuildLinks places bearer tokens in the URL fragment, never in the query
// string or path.
func BuildLinks(viewerBase, roomID, outSecret, inSecret string) (Links, error) {
	if viewerBase == "" {
		viewerBase = DefaultViewerBase
	}
	base, err := url.Parse(strings.TrimSpace(viewerBase))
	if err != nil {
		return Links{}, fmt.Errorf("parse viewer base: %w", err)
	}
	if base.Scheme == "" || base.Host == "" {
		return Links{}, fmt.Errorf("viewer base must include scheme and host")
	}
	if roomID == "" || outSecret == "" {
		return Links{}, fmt.Errorf("room id and output secret are required")
	}

	base.Path = strings.TrimRight(base.Path, "/") + "/t/" + url.PathEscape(roomID)
	base.RawQuery = ""
	base.Fragment = "k=" + url.QueryEscape(outSecret)
	readOnly := base.String()

	writable := ""
	if inSecret != "" {
		base.Fragment = "k=" + url.QueryEscape(outSecret) + "&i=" + url.QueryEscape(inSecret)
		writable = base.String()
	}

	return Links{ReadOnly: readOnly, Writable: writable}, nil
}
