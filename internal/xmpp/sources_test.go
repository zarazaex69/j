package xmpp

import (
	"strings"
	"testing"
	"time"

	"github.com/txix-open/j/internal/jingle"
)

// injectBridgeInitiate feeds a minimal Jicofo (bridge) session-initiate with
// the given sid (and optional <json-message> body) and waits until it is
// tracked as the last bridge jingle.
func injectBridgeInitiate(t *testing.T, c *Conn, mt *mockTransport, sid, jsonMessage string) {
	t.Helper()
	var jmsg string
	if jsonMessage != "" {
		jmsg = "<json-message xmlns='http://jitsi.org/jitmeet'>" + jsonMessage + "</json-message>"
	}
	stanza := fmtBridgeInitiate(sid, jmsg)
	mt.inject(stanza)
	select {
	case got := <-c.bridgeJingles:
		if got != stanza {
			t.Fatalf("bridge jingle = %q, want the injected stanza", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for bridge jingle")
	}
}

func fmtBridgeInitiate(sid, jmsg string) string {
	return `<iq from="testroom@conference.test.example.com/focus" id="si_` + sid + `" type="set" xmlns="jabber:client"><jingle xmlns="urn:xmpp:jingle:1" action="session-initiate" sid="` + sid + `"><bridge-session xmlns="http://jitsi.org/protocol/focus"/>` + jmsg + `</jingle></iq>`
}

func sourceAddStanza(id, sid, jsonMessage string) string {
	return `<iq from="testroom@conference.test.example.com/focus" id="` + id + `" type="set" xmlns="jabber:client"><jingle xmlns="urn:xmpp:jingle:1" action="source-add" sid="` + sid + `"><json-message xmlns='http://jitsi.org/jitmeet'>` + jsonMessage + `</json-message></jingle></iq>`
}

func sourceRemoveStanza(id, sid, jsonMessage string) string {
	return `<iq from="testroom@conference.test.example.com/focus" id="` + id + `" type="set" xmlns="jabber:client"><jingle xmlns="urn:xmpp:jingle:1" action="source-remove" sid="` + sid + `"><json-message xmlns='http://jitsi.org/jitmeet'>` + jsonMessage + `</json-message></jingle></iq>`
}

func waitSourceEvent(t *testing.T, c *Conn) jingle.SourceEvent {
	t.Helper()
	select {
	case ev := <-c.SourceEvents():
		return ev
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for source event")
		return jingle.SourceEvent{}
	}
}

func requireNoSourceEvent(t *testing.T, c *Conn) {
	t.Helper()
	select {
	case ev := <-c.SourceEvents():
		t.Fatalf("unexpected source event: %#v", ev)
	case <-time.After(200 * time.Millisecond):
	}
}

func requireAcked(t *testing.T, mt *mockTransport, id string) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	for _, s := range mt.drain() {
		if strings.Contains(s, `id="`+id+`"`) && strings.Contains(s, `type="result"`) {
			return
		}
	}
	t.Errorf("expected IQ result for %s", id)
}

func TestSourceAdd_MergedBySid(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	injectBridgeInitiate(t, c, mt, "s1", "")

	// The stanza carries a participant AND the "jvb" mix-streams key —
	// only the participant lands in the map.
	mt.inject(sourceAddStanza("sa_1", "s1",
		`{"sources":{"33cc242e":[[],[],[{"s":3622386982,"n":"33cc242e-a0","m":"33cc242e-audio-0-2 uuid-2"}]],`+
			`"jvb":[[],[],[{"s":68263839,"n":"jvb-a0","m":"mixed"}]]}}`))

	ev := waitSourceEvent(t, c)
	if ev.Action != "source-add" {
		t.Errorf("event action = %q, want source-add", ev.Action)
	}
	if _, ok := ev.Sources["jvb"]; ok {
		t.Errorf("event must not carry the jvb mix streams: %#v", ev.Sources)
	}
	if got := ev.Sources["33cc242e"]; len(got) != 1 || got[0].SSRC != 3622386982 {
		t.Errorf("event sources = %#v", ev.Sources)
	}

	got := c.Sources()
	src, ok := got["33cc242e"]
	if !ok || len(src) != 1 {
		t.Fatalf("Sources() = %#v, want 33cc242e with 1 source", got)
	}
	if _, ok := got["jvb"]; ok {
		t.Errorf("Sources() must not carry the jvb mix streams: %#v", got)
	}
	if src[0].SSRC != 3622386982 || src[0].Name != "33cc242e-a0" || src[0].Kind != "audio" ||
		src[0].MSID != "33cc242e-audio-0-2 uuid-2" {
		t.Errorf("source = %#v", src[0])
	}
	if got := c.SSRCOwners(); got[3622386982] != "33cc242e" {
		t.Errorf("SSRCOwners()[3622386982] = %q, want 33cc242e", got[3622386982])
	}

	requireAcked(t, mt, "sa_1")
}

func TestSourceAdd_ForeignSidIgnored(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	injectBridgeInitiate(t, c, mt, "s1", "")
	mt.inject(sourceAddStanza("sa_2", "stale-sid",
		`{"sources":{"33cc242e":[[],[],[{"s":3622386982,"n":"33cc242e-a0","m":"m"}]]}}`))

	requireNoSourceEvent(t, c)
	if got := c.Sources(); len(got) != 0 {
		t.Errorf("Sources() = %#v, want empty (foreign sid must be ignored)", got)
	}
	// The stanza is still acked: XMPP requires an answer for an IQ set.
	requireAcked(t, mt, "sa_2")
}

func TestSourceAdd_BeforeInitiateIgnored(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	// No session-initiate yet: lastBridgeSID is empty, the stanza is ignored.
	mt.inject(sourceAddStanza("sa_3", "s1",
		`{"sources":{"33cc242e":[[],[],[{"s":3622386982,"n":"33cc242e-a0","m":"m"}]]}}`))

	requireNoSourceEvent(t, c)
	if got := c.Sources(); len(got) != 0 {
		t.Errorf("Sources() = %#v, want empty (no bridge session yet)", got)
	}
	requireAcked(t, mt, "sa_3")
}

func TestSourceAdd_DuplicateSSRCSkipped(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	injectBridgeInitiate(t, c, mt, "s1", "")
	body := `{"sources":{"33cc242e":[[],[],[{"s":3622386982,"n":"33cc242e-a0","m":"m"}]]}}`
	mt.inject(sourceAddStanza("sa_4", "s1", body))
	waitSourceEvent(t, c)
	mt.inject(sourceAddStanza("sa_5", "s1", body))
	waitSourceEvent(t, c)

	got := c.Sources()
	if src := got["33cc242e"]; len(src) != 1 {
		t.Errorf("Sources()[33cc242e] = %#v, want 1 source (duplicate SSRC must not stack)", src)
	}
}

func TestSourceRemove(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	injectBridgeInitiate(t, c, mt, "s1", "")
	mt.inject(sourceAddStanza("sa_6", "s1",
		`{"sources":{"aaaa1111":[[],[],[{"s":1,"n":"aaaa1111-a0","m":"m1"},{"s":2,"n":"aaaa1111-v0","m":"m2"}]]}}`))
	waitSourceEvent(t, c)
	if src := c.Sources()["aaaa1111"]; len(src) != 2 {
		t.Fatalf("Sources()[aaaa1111] = %#v, want 2 sources", src)
	}

	// Remove one source: the other survives.
	mt.inject(sourceRemoveStanza("sr_1", "s1",
		`{"sources":{"aaaa1111":[[],[],[{"s":1,"n":"aaaa1111-a0","m":"m1"}]]}}`))
	ev := waitSourceEvent(t, c)
	if ev.Action != "source-remove" {
		t.Errorf("event action = %q, want source-remove", ev.Action)
	}
	got := c.Sources()
	if src := got["aaaa1111"]; len(src) != 1 || src[0].SSRC != 2 {
		t.Errorf("Sources()[aaaa1111] = %#v, want only SSRC 2", src)
	}
	owners := c.SSRCOwners()
	if _, ok := owners[1]; ok {
		t.Errorf("SSRCOwners() still has removed SSRC 1: %#v", owners)
	}

	// Remove the last source: the endpoint entry is dropped.
	mt.inject(sourceRemoveStanza("sr_2", "s1",
		`{"sources":{"aaaa1111":[[],[],[{"s":2,"n":"aaaa1111-v0","m":"m2"}]]}}`))
	waitSourceEvent(t, c)
	if got := c.Sources(); len(got) != 0 {
		t.Errorf("Sources() = %#v, want empty", got)
	}
}

func TestPresenceUnavailable_CleansSources(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	injectBridgeInitiate(t, c, mt, "s1", "")
	mt.inject(sourceAddStanza("sa_7", "s1",
		`{"sources":{"33cc242e":[[],[],[{"s":3622386982,"n":"33cc242e-a0","m":"m"}]]}}`))
	waitSourceEvent(t, c)
	mt.inject(`<presence from="testroom@conference.test.example.com/33cc242e" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"><item role="participant"/></x></presence>`)
	time.Sleep(50 * time.Millisecond)
	occs := c.Occupants()
	if _, ok := occs["33cc242e"]; !ok {
		t.Fatal("participant 33cc242e must be present before the leave")
	}

	mt.inject(`<presence from="testroom@conference.test.example.com/33cc242e" type="unavailable" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"><item role="none"/></x></presence>`)
	time.Sleep(50 * time.Millisecond)

	if occs := c.Occupants(); len(occs) != 0 {
		t.Errorf("Occupants() = %#v, want empty", occs)
	}
	if got := c.Sources(); len(got) != 0 {
		t.Errorf("Sources() = %#v, want empty (left participant's sources must be cleaned)", got)
	}
}

func TestInitiate_MixStreamsSkipped(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	// This deployment's session-initiate carries only the "jvb" mix streams.
	injectBridgeInitiate(t, c, mt, "s1",
		`{"sources":{"jvb":[[{"s":3215222712,"n":"jvb-v0","m":"mixedmslabel mixedlabelvideo0"}],[],[{"s":68263839,"n":"jvb-a0","m":"mixedmslabel mixedlabelaudio0"}]]}}`)

	if got := c.Sources(); len(got) != 0 {
		t.Errorf("Sources() = %#v, want empty (jvb mix streams are not participants)", got)
	}
	if got := c.SSRCOwners(); len(got) != 0 {
		t.Errorf("SSRCOwners() = %#v, want empty", got)
	}
}

func TestInitiate_ParticipantSourcesMerged(t *testing.T) {
	mt := newMockTransport()
	c := newTestConn(mt)
	go c.readLoop()
	defer c.Close()

	// Other deployments may carry participant sources in the initiate itself.
	injectBridgeInitiate(t, c, mt, "s1",
		`{"sources":{"33cc242e":[[],[],[{"s":3622386982,"n":"33cc242e-a0","m":"m"}]]}}`)

	got := c.Sources()
	if src := got["33cc242e"]; len(src) != 1 || src[0].SSRC != 3622386982 {
		t.Errorf("Sources()[33cc242e] = %#v, want 1 source", src)
	}
}
