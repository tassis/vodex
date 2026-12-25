package media

import (
	"net/url"
	"regexp"
	"strings"
)

var validID = regexp.MustCompile(`^[\w-]{11}$`)

func VideoID(raw string) string {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	var v string
	switch strings.ToLower(u.Hostname()) {
	case "youtu.be":
		v = parts[0]
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		switch parts[0] {
		case "watch":
			v = u.Query().Get("v")
		case "live", "shorts", "embed":
			if len(parts) > 1 {
				v = parts[1]
			}
		}
	}
	if !ValidVideoID(v) {
		return ""
	}
	return v
}

func ValidVideoID(id string) bool { return validID.MatchString(id) }
