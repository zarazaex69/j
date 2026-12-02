package jingle

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SourceInfo is a single RTP source announced in a jingle <json-message>
// element (the "json-encoded-sources" extension). Endpoint sources are keyed
// by the participant's MUC id; the JVB mix streams are keyed by "jvb".
type SourceInfo struct {
	SSRC uint32
	Name string // "<endpoint-id>-a0" / "<endpoint-id>-v0"
	Kind string // "audio" | "video" — derived from the Name suffix
	MSID string
}

// SourceEvent is the parsed payload of one jingle source-add / source-remove
// stanza: the endpoint -> sources map carried in <json-message>.
type SourceEvent struct {
	Action  string // "source-add" | "source-remove"
	Sources map[string][]SourceInfo
}

// jsonSources is the wire format of <json-message>:
// {"sources": {"<endpoint-id>": [[video...], [...], [audio...]]}}.
type jsonSources struct {
	Sources map[string][][]jsonSource `json:"sources"`
}

type jsonSource struct {
	SSRC uint32 `json:"s"`
	Name string `json:"n"`
	MSID string `json:"m"`
}

// ParseJSONSources extracts the <json-message> element from a jingle stanza,
// decodes the JSON sources and flattens the per-endpoint slot arrays into a
// single list. The parser returns everything verbatim, including the "jvb"
// mix-streams key — filtering is the caller's job.
//
// Stanzas without <json-message> yield an empty map, not an error:
// deployments that carry sources in the SDP <source> elements instead.
// Malformed JSON inside <json-message> is an error.
func ParseJSONSources(stanza string) (map[string][]SourceInfo, error) {
	raw := extractJSONMessage(stanza)
	if raw == "" {
		return map[string][]SourceInfo{}, nil
	}

	var js jsonSources
	if err := json.Unmarshal([]byte(raw), &js); err != nil {
		return nil, fmt.Errorf("jingle: unmarshal json sources: %w", err)
	}

	out := make(map[string][]SourceInfo, len(js.Sources))
	for endpoint, slots := range js.Sources {
		for _, slot := range slots {
			for _, src := range slot {
				out[endpoint] = append(out[endpoint], SourceInfo{
					SSRC: src.SSRC,
					Name: src.Name,
					Kind: sourceKind(src.Name),
					MSID: src.MSID,
				})
			}
		}
	}
	return out, nil
}

// extractJSONMessage returns the XML-unescaped text content of the
// <json-message> element, or "" when the stanza has none.
func extractJSONMessage(stanza string) string {
	start := strings.Index(stanza, "<json-message")
	if start == -1 {
		return ""
	}
	open := strings.IndexByte(stanza[start:], '>')
	if open == -1 {
		return ""
	}
	content := start + open + 1
	end := strings.Index(stanza[content:], "</json-message>")
	if end == -1 {
		return ""
	}
	return unescapeJSONEntities(stanza[content : content+end])
}

// sourceKind derives the media kind from the source name suffix
// ("...-a0" -> audio, "...-v0" -> video). Endpoint ids carry no dash, so the
// last dash separates the id from the kind. Returns "" when undecidable.
func sourceKind(name string) string {
	dash := strings.LastIndexByte(name, '-')
	if dash == -1 || dash == len(name)-1 {
		return ""
	}
	switch name[dash+1] {
	case 'a':
		return "audio"
	case 'v':
		return "video"
	}
	return ""
}

// unescapeJSONEntities reverses the XML character references Prosody applies
// to the JSON payload (&quot; and friends).
func unescapeJSONEntities(s string) string {
	r := strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&amp;", "&")
	return r.Replace(s)
}
