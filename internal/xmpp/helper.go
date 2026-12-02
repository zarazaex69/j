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

// isKickMessage reports whether a MUC presence stanza carries a kick (307)
// or ban (321) status code in its muc#user item.
func isKickMessage(msg string) bool {
	type presence struct {
		X struct {
			Status []struct {
				Code string `xml:"code,attr"`
			} `xml:"status"`
		} `xml:"x"`
	}

	var p presence
	if err := xml.Unmarshal([]byte(msg), &p); err != nil {
		return false
	}

	for _, st := range p.X.Status {
		if st.Code == "307" || st.Code == "321" {
			return true
		}
	}

	return false
}

// isDestroyMessage reports whether a MUC presence stanza carries a
// <destroy> element in its muc#user item, i.e. the room was destroyed
// (the meeting was closed). The <reason> text is irrelevant; the destroy
// element may be present without it.
func isDestroyMessage(msg string) bool {
	type presence struct {
		X struct {
			Destroy *struct{} `xml:"destroy"`
		} `xml:"x"`
	}

	var p presence
	if err := xml.Unmarshal([]byte(msg), &p); err != nil {
		return false
	}

	return p.X.Destroy != nil
}

// IsSessionInitiate reports whether msg is a jingle session initiate stanza
func IsSessionInitiate(msg string) bool {
	return strings.Contains(msg, "jingle") && strings.Contains(msg, "session-initiate")
}

// IsBridgeJingle reports whether a jingle stanza belongs to the Jicofo (video
// bridge) session rather than a P2P session-initiate sent by another
// participant. Jicofo marks its session-initiate/transport-replace stanzas
// with a <bridge-session xmlns="http://jitsi.org/protocol/focus"> element.
func IsBridgeJingle(jingle string) bool {
	return strings.Contains(jingle, "bridge-session")
}
