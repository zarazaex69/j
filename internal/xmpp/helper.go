package xmpp

import (
	"encoding/xml"
	"strings"
)

// extractNick returns the displayed name from a presence stanza's
// <nick xmlns='http://jabber.org/protocol/nick'> element (XEP-0077).
// Returns "" if absent or malformed.
func extractNick(msg string) string {
	type presence struct {
		Nick struct {
			Value string `xml:",chardata"`
		} `xml:"nick"`
	}
	var p presence
	if err := xml.Unmarshal([]byte(msg), &p); err != nil {
		return ""
	}
	return strings.TrimSpace(p.Nick.Value)
}
