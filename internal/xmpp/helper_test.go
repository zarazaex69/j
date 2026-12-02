package xmpp

import (
	"fmt"
	"testing"
	"time"
)

// realPresenceExample is a presence stanza captured from a live Jitsi server
// (Prosody: single-quoted attributes, UTF-8 displayed name, e2ee/caps children).
const realPresenceExample = `<presence to='bd92b9f3-0afa-42b5-a1d9-212dc0474d0c@meet.txix.ru/-EgZXKYIA6zO' xmlns='jabber:client'
    from='excessclinicshousevanishingly@conference.meet.txix.ru/f58c1572' xml:lang='en'>
    <stats-id>Sigurd-KCg</stats-id>
    <c xmlns='http://jabber.org/protocol/caps' node='https://jitsi.org/jitsi-meet' hash='sha-1'
        ver='sIStOjIEt546lCM+dDRuEhNVlXM=' />
    <features>
        <feature var='https://jitsi.org/meet/e2ee' />
    </features>
    <SourceInfo>{}</SourceInfo>
    <jitsi_participant_codecList>av1,vp9,vp8,h264</jitsi_participant_codecList>
    <nick xmlns='http://jabber.org/protocol/nick'>Test monster</nick>
    <jitsi_participant_e2ee.idKey.curve25519>awB/y8zgv9AyrSvz1yhkVu7/smNO4vT9MqYFkYUJomo</jitsi_participant_e2ee.idKey.curve25519>
    <jitsi_participant_e2ee.idKey.ed25519>ERhTUUvEq/koWjPbzcJnUOOoQg8fXCR0ovv59OeZvuQ</jitsi_participant_e2ee.idKey.ed25519>
    <jitsi_participant_voiceAgentConsent>[]</jitsi_participant_voiceAgentConsent>
    <x xmlns='vcard-temp:x:update'>
        <photo />
    </x>
    <occupant-id xmlns='urn:xmpp:occupant-id:0' id='Xz6X7PYOqq33wPKqNCB7tYOSNoDqm3Y+xy//yzKVQyg=' />
    <x xmlns='http://jabber.org/protocol/muc#user'>
        <item jid='f58c1572-bef6-4749-bb9a-3f0b006a968a@meet.txix.ru/YxnYVeigQtkP' role='moderator'
            affiliation='owner' />
    </x>
</presence>`

func TestExtractNick(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want string
	}{
		{
			name: "real presence stanza",
			msg:  realPresenceExample,
			want: "Test monster",
		},
		{
			name: "double quoted attributes",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"><nick xmlns="http://jabber.org/protocol/nick">Alice</nick></presence>`,
			want: "Alice",
		},
		{
			name: "xml entities are unescaped",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"><nick xmlns="http://jabber.org/protocol/nick">Smith &amp; Jones</nick></presence>`,
			want: "Smith & Jones",
		},
		{
			name: "surrounding whitespace is trimmed",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"><nick xmlns="http://jabber.org/protocol/nick">  Bob  </nick></presence>`,
			want: "Bob",
		},
		{
			name: "no nick element",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"/></presence>`,
			want: "",
		},
		{
			name: "empty self-closing nick",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"><nick xmlns="http://jabber.org/protocol/nick"/></presence>`,
			want: "",
		},
		{
			name: "malformed xml",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"><nick>Unclosed`,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractNick(tt.msg); got != tt.want {
				t.Errorf("extractNick() = %q, want %q", got, tt.want)
			}
		})
	}
}

// realKickExample is a kick stanza captured from a live Jitsi server
// (Prosody: our own unavailable presence, muc#user status 307, kick reason).
const realKickExample = `<presence type='unavailable' xmlns='jabber:client'
    to='e168f7b7-9724-4a85-9821-4d50d087dc7b@meet.txix.ru/ox6NNasXGw-V'
    from='drivingdeadlinesexperimentweekly@conference.meet.txix.ru/e168f7b7'>
    <occupant-id id='eCK9YEdgHpOcP8Pi8JIxEyZt2/tZ24ltCbEXUmoNUCI=' xmlns='urn:xmpp:occupant-id:0' />
    <x xmlns='http://jabber.org/protocol/muc#user'>
        <status code='307' />
        <item jid='e168f7b7-9724-4a85-9821-4d50d087dc7b@meet.txix.ru/ox6NNasXGw-V' role='none'
            affiliation='none'>
            <actor nick='58b7a825' />
            <reason>You have been kicked.</reason>
        </item>
        <status code='110' />
    </x>
</presence>`

// realMeetingCloseExample is a stanza captured from a live Jitsi server:
// when the meeting is closed the MUC is destroyed and every occupant gets
// our own unavailable presence with a muc#user <destroy> element. Note the
// status code is 110, NOT 307 — the <destroy> element is the signal.
const realMeetingCloseExample = `<presence type='unavailable' xmlns='jabber:client'
    to='ccd8f4be-7b0f-4f78-afb6-42b934692360@meet.txix.ru/78QcSuIwlS2I'
    from='roughsundaysdifferoften@conference.meet.txix.ru/ccd8f4be'>
    <occupant-id id='W8eloPuPOIcUGdnRpe5dcumQrqPRhy2b7BaxUlUBeHI=' xmlns='urn:xmpp:occupant-id:0' />
    <x xmlns='http://jabber.org/protocol/muc#user'>
        <destroy>
            <reason>The meeting has been terminated</reason>
        </destroy>
        <item role='none' affiliation='none'
            jid='ccd8f4be-7b0f-4f78-afb6-42b934692360@meet.txix.ru/78QcSuIwlS2I' />
        <status code='110' />
    </x>
</presence>`

func TestIsDestroyMessage(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{
			name: "real meeting close stanza",
			msg:  realMeetingCloseExample,
			want: true,
		},
		{
			name: "destroy without reason",
			msg:  `<presence type="unavailable" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"><destroy/><item role="none" affiliation="none" /></x></presence>`,
			want: true,
		},
		{
			name: "kick stanza has no destroy",
			msg:  realKickExample,
			want: false,
		},
		{
			name: "normal leave echo has no destroy",
			msg:  `<presence type="unavailable" xmlns="jabber:client" from="room@conference.test/n1"><x xmlns="http://jabber.org/protocol/muc#user"><item jid="room@conference.test/n1" role="none" affiliation="none" /></x></presence>`,
			want: false,
		},
		{
			name: "no muc user x element",
			msg:  `<presence type="unavailable" xmlns="jabber:client" from="room@conference.test/n1" />`,
			want: false,
		},
		{
			name: "malformed xml",
			msg:  `<presence type="unavailable" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"><destroy>`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDestroyMessage(tt.msg); got != tt.want {
				t.Errorf("isDestroyMessage() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsKickMessage(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{
			name: "real kick stanza",
			msg:  realKickExample,
			want: true,
		},
		{
			name: "ban status code",
			msg:  `<presence type="unavailable" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"><status code="321" /><item role="none" affiliation="none" /></x></presence>`,
			want: true,
		},
		{
			name: "normal leave echo has no status codes",
			msg:  `<presence type="unavailable" xmlns="jabber:client" from="room@conference.test/n1"><x xmlns="http://jabber.org/protocol/muc#user"><item jid="room@conference.test/n1" role="none" affiliation="none" /></x></presence>`,
			want: false,
		},
		{
			name: "join status codes are not a kick",
			msg:  `<presence xmlns="jabber:client" from="room@conference.test/n1"><x xmlns="http://jabber.org/protocol/muc#user"><status code="110" /><item role="participant" /></x></presence>`,
			want: false,
		},
		{
			name: "no muc user x element",
			msg:  `<presence type="unavailable" xmlns="jabber:client" from="room@conference.test/n1" />`,
			want: false,
		},
		{
			name: "malformed xml",
			msg:  `<presence type="unavailable" xmlns="jabber:client"><x xmlns="http://jabber.org/protocol/muc#user"><status code="307" />`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isKickMessage(tt.msg); got != tt.want {
				t.Errorf("isKickMessage() = %v, want %v", got, tt.want)
			}
		})
	}
}

// realBridgeInitiateExample is a Jicofo session-initiate as captured from a
// live Jitsi server: the <bridge-session> element (namespace
// http://jitsi.org/protocol/focus) marks the video-bridge Jingle session.
const realBridgeInitiateExample = `<iq from='jicofo@focus.meet.txix.ru/1' id='inv_1' to='room@conference.meet.txix.ru/nick1' type='set' xmlns='jabber:client'><jingle action='session-initiate' initiator='jicofo@focus.meet.txix.ru/1' sid='1700000000000' xmlns='urn:xmpp:jingle:1'><bridge-session id='bs-42' region='eu' xmlns='http://jitsi.org/protocol/focus'/><content creators='initiator' name='audio' senders='both'><description xmlns='urn:xmpp:jingle:apps:sdp:0' media='audio'><sdp>v=0
o=jitsi-meet 1 1 IN IP4 0.0.0.0
</sdp></description></content></jingle></iq>`

func TestIsBridgeJingle(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{
			name: "jicofo session-initiate",
			msg:  realBridgeInitiateExample,
			want: true,
		},
		{
			name: "prefixed namespace binding",
			msg:  `<jingle xmlns="urn:xmpp:jingle:1" action="session-initiate"><bs:bridge-session id="1" xmlns:bs="http://jitsi.org/protocol/focus"/></jingle>`,
			want: true,
		},
		{
			name: "p2p session-initiate has no bridge-session",
			msg:  `<iq from="room@conference.test/n1" type="set"><jingle xmlns="urn:xmpp:jingle:1" action="session-initiate" initiator="room@conference.test/n1" sid="p2p"><content name="audio"/></jingle></iq>`,
			want: false,
		},
		{
			name: "non-jingle stanza",
			msg:  `<presence from="room@conference.test/n1" xmlns="jabber:client"/>`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsBridgeJingle(tt.msg); got != tt.want {
				t.Errorf("IsBridgeJingle() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestIsKickedFlagViaReadLoop checks the wiring: the flag is set only when
// our OWN presence goes unavailable with a kick/ban status code or a
// <destroy> element (meeting closed).
func TestIsKickedFlagViaReadLoop(t *testing.T) {
	const ownJID = "testroom@conference.test.example.com/testnick"

	tests := []struct {
		name  string
		from  string
		inner string // raw elements inside the muc#user <x>, "" = none
		want  bool
	}{
		{name: "own kick", from: ownJID, inner: `<status code='307' />`, want: true},
		{name: "own ban", from: ownJID, inner: `<status code='321' />`, want: true},
		{name: "own meeting closed (destroy)", from: ownJID, inner: `<destroy><reason>The meeting has been terminated</reason></destroy><status code='110' />`, want: true},
		{name: "own normal leave", from: ownJID, inner: "", want: false},
		{name: "other occupant kicked", from: "testroom@conference.test.example.com/othernick", inner: `<status code='307' />`, want: false},
		{name: "other occupant meeting closed (destroy)", from: "testroom@conference.test.example.com/othernick", inner: `<destroy/><status code='110' />`, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mt := newMockTransport()
			c := newTestConn(mt)
			c.stanzas = make(chan string, 512)
			go c.readLoop()
			defer c.Close()

			mt.inject(fmt.Sprintf(
				`<presence type='unavailable' xmlns='jabber:client' from='%s'><x xmlns='http://jabber.org/protocol/muc#user'>%s<item role='none' affiliation='none' /></x></presence>`,
				tt.from, tt.inner))
			time.Sleep(200 * time.Millisecond)

			if got := c.IsKicked(); got != tt.want {
				t.Errorf("IsKicked() = %v, want %v", got, tt.want)
			}
		})
	}
}
