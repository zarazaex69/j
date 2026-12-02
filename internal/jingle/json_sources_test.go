package jingle

import (
	"reflect"
	"testing"
)

// Real source-add stanza from the meet.txix.ru trace (2026-12-02): JSON is
// XML-escaped inside <json-message>, audio source in the third slot.
const traceSourceAddStanza = `<iq xmlns='jabber:client' to='be1c0072-f9c1-4ac7-bd3b-1f77a1221b22@meet.txix.ru/Jvm3VVq7JYKE'
	xml:lang='en-US' from='roughsundaysdifferoften@conference.meet.txix.ru/focus' type='set'
	id='YmUxYzAwNzItZjljMS00YWM3LWJkM2ItMWY3N2ExMjIxYjIy'><jingle action='source-add' sid='3rrefk3udr5ps' xmlns='urn:xmpp:jingle:1'><json-message xmlns='http://jitsi.org/jitmeet'>{&quot;sources&quot;:{&quot;33cc242e&quot;:[[],[],[{&quot;s&quot;:3622386982,&quot;n&quot;:&quot;33cc242e-a0&quot;,&quot;m&quot;:&quot;33cc242e-audio-0-2 bddcefe6-11c7-4a16-9bf4-a3e6c7c4fcff-2&quot;}]]}}</json-message></jingle></iq>`

func TestParseJSONSources_TraceSourceAdd(t *testing.T) {
	got, err := ParseJSONSources(traceSourceAddStanza)
	if err != nil {
		t.Fatalf("ParseJSONSources: %v", err)
	}
	want := map[string][]SourceInfo{
		"33cc242e": {
			{SSRC: 3622386982, Name: "33cc242e-a0", Kind: "audio", MSID: "33cc242e-audio-0-2 bddcefe6-11c7-4a16-9bf4-a3e6c7c4fcff-2"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseJSONSources = %#v, want %#v", got, want)
	}
}

func TestParseJSONSources_FlattensSlotsAndKinds(t *testing.T) {
	raw := `{"sources":{"aaaa1111":[[{"s":1,"n":"aaaa1111-v0","m":"m1"},{"s":2,"n":"aaaa1111-v1","m":"m1b"}],[],[{"s":3,"n":"aaaa1111-a0","m":"m2"}]],` +
		`"bbbb2222":[[],[],[{"s":4,"n":"bbbb2222-a0","m":"m3"}]]}}`
	stanza := `<iq type='set'><jingle action='source-add' sid='x'><json-message>` + raw + `</json-message></jingle></iq>`

	got, err := ParseJSONSources(stanza)
	if err != nil {
		t.Fatalf("ParseJSONSources: %v", err)
	}
	want := map[string][]SourceInfo{
		"aaaa1111": {
			{SSRC: 1, Name: "aaaa1111-v0", Kind: "video", MSID: "m1"},
			{SSRC: 2, Name: "aaaa1111-v1", Kind: "video", MSID: "m1b"},
			{SSRC: 3, Name: "aaaa1111-a0", Kind: "audio", MSID: "m2"},
		},
		"bbbb2222": {
			{SSRC: 4, Name: "bbbb2222-a0", Kind: "audio", MSID: "m3"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseJSONSources = %#v, want %#v", got, want)
	}
}

func TestParseJSONSources_InitiateMixStreams(t *testing.T) {
	// The parser returns the "jvb" mix-streams key verbatim — filtering is
	// the caller's job. Slot order: video (slot 0) before audio (slot 2).
	raw := `{"sources":{"jvb":[[{"s":3215222712,"n":"jvb-v0","m":"mixedmslabel mixedlabelvideo0"}],[],[{"s":68263839,"n":"jvb-a0","m":"mixedmslabel mixedlabelaudio0"}]]}}`
	stanza := `<iq type='set'><jingle action='session-initiate' sid='x'><json-message>` + raw + `</json-message></jingle></iq>`

	got, err := ParseJSONSources(stanza)
	if err != nil {
		t.Fatalf("ParseJSONSources: %v", err)
	}
	want := map[string][]SourceInfo{
		"jvb": {
			{SSRC: 3215222712, Name: "jvb-v0", Kind: "video", MSID: "mixedmslabel mixedlabelvideo0"},
			{SSRC: 68263839, Name: "jvb-a0", Kind: "audio", MSID: "mixedmslabel mixedlabelaudio0"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseJSONSources = %#v, want %#v", got, want)
	}
}

func TestParseJSONSources_NoJSONMessage(t *testing.T) {
	// Classic XML source-add (no <json-message>): empty result, no error.
	stanza := `<iq type='set'><jingle action='source-add' sid='abc'><content name='video'><description xmlns='urn:xmpp:jingle:apps:rtp:1' media='video'><source xmlns='urn:xmpp:jingle:apps:rtp:1' ssrc='123'/></description></content></jingle></iq>`

	got, err := ParseJSONSources(stanza)
	if err != nil {
		t.Fatalf("ParseJSONSources: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("ParseJSONSources = %#v, want empty", got)
	}
}

func TestParseJSONSources_MalformedJSON(t *testing.T) {
	stanza := `<iq type='set'><jingle action='source-add' sid='x'><json-message>{not json</json-message></jingle></iq>`

	if _, err := ParseJSONSources(stanza); err == nil {
		t.Fatal("ParseJSONSources: expected error for malformed JSON, got nil")
	}
}

func TestSourceKind(t *testing.T) {
	tests := []struct {
		name, want string
	}{
		{"33cc242e-a0", "audio"},
		{"33cc242e-v0", "video"},
		{"aaaa1111-v2", "video"},
		{"jvb-a0", "audio"},
		{"no-dash", ""},
		{"", ""},
		{"33cc242e-", ""},
		{"33cc242e-x0", ""},
	}
	for _, tt := range tests {
		if got := sourceKind(tt.name); got != tt.want {
			t.Errorf("sourceKind(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
