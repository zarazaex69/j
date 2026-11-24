package xmpp

import "testing"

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
