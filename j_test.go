package j

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/txix-open/j/internal/xmpp"
)

// fakeXMPP is a minimal in-process XMPP WebSocket server: it serves
// /config.js, completes the dial handshake (SASL ANONYMOUS, bind, session,
// stream management), and can inject stanzas the same way mockTransport
// does in the internal/xmpp tests.
type fakeXMPP struct {
	srv *httptest.Server

	mu sync.Mutex
	ws *websocket.Conn
}

func startFakeXMPP(t *testing.T) *fakeXMPP {
	t.Helper()
	f := &fakeXMPP{}

	mux := http.NewServeMux()
	mux.HandleFunc("/config.js", func(w http.ResponseWriter, _ *http.Request) {
		const configJS = `config.hosts.domain = 'test.example.com';
config.hosts.muc = 'conference.test.example.com';
config.websocket = 'wss://HOST/xmpp-websocket';`
		_, _ = w.Write([]byte(strings.ReplaceAll(configJS, "HOST", f.host())))
	})
	mux.HandleFunc("/xmpp-websocket", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close(websocket.StatusNormalClosure, "")
		f.mu.Lock()
		f.ws = ws
		f.mu.Unlock()
		for {
			_, msg, err := ws.Read(r.Context())
			if err != nil {
				return
			}
			switch {
			case strings.Contains(string(msg), "<open"):
				f.inject(`<features xmlns="urn:ietf:params:xml:ns:xmpp-framing"><mechanisms xmlns="urn:ietf:params:xml:ns:xmpp-sasl"><mechanism>ANONYMOUS</mechanism></mechanisms></features>`)
			case strings.Contains(string(msg), "<auth"):
				f.inject(`<success xmlns="urn:ietf:params:xml:ns:xmpp-sasl"/>`)
			case strings.Contains(string(msg), "bind_1"):
				f.inject(`<iq type="result" id="bind_1" xmlns="jabber:client"><bind xmlns="urn:ietf:params:xml:ns:xmpp-bind"><jid>abcdef012345@conference.test.example.com</jid></bind></iq>`)
			case strings.Contains(string(msg), "sess_1"):
				f.inject(`<iq type="result" id="sess_1" xmlns="jabber:client"/>`)
			case strings.Contains(string(msg), "<enable"):
				f.inject(`<enabled xmlns="urn:xmpp:sm:3" id="sm1"/>`)
			}
		}
	})

	f.srv = httptest.NewTLSServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeXMPP) host() string {
	return strings.TrimPrefix(f.srv.URL, "https://")
}

// inject pushes a raw stanza to the connected client.
func (f *fakeXMPP) inject(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ws != nil {
		_ = f.ws.Write(context.Background(), websocket.MessageText, []byte(s))
	}
}

// newTestSession dials the fake XMPP server and returns a Session wired
// to it. The bound nick is "abcdef01" (first 8 chars of the bind JID).
func newTestSession(t *testing.T) (*Session, *fakeXMPP) {
	t.Helper()
	f := startFakeXMPP(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := xmpp.Dial(ctx, f.host(), "testroom", false, true, nil)
	if err != nil {
		t.Fatalf("xmpp.Dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &Session{Conn: conn, closed: make(chan struct{})}, f
}

// realDelayedMessageExample is captured from a live Jitsi server (Prosody):
// a room message replayed after we joined, carrying an XEP-0059 <delay/>
// element. See tmp/delayed-message-example.xml.
const realDelayedMessageExample = `<message xmlns='jabber:client' to='30b79ed6-9ffc-4e06-8d1c-1b26a1b7a9f7@meet.txix.ru/DY8un01LW93k'
    id='f4655027-e288-4fcf-b61a-33ce31b15bb6'
    from='roughsundaysdifferoften@conference.meet.txix.ru/4f9d42e5' type='groupchat' xml:lang='en'>
    <body>hello</body>
    <occupant-id id='8LQmYgNBlfS6GUg6Q/XyAZzBD+ms5yBJVmAeNF6HPhQ=' xmlns='urn:xmpp:occupant-id:0' />
    <delay xmlns='urn:xmpp:delay' from='roughsundaysdifferoften@conference.meet.txix.ru'
        stamp='2026-11-25T16:26:53Z' />
</message>`

func TestSessionMessages(t *testing.T) {
	tests := []struct {
		name   string
		stanza string
		want   Message
	}{
		{
			name:   "live groupchat message",
			stanza: `<message from='testroom@conference.test.example.com/othernick' xmlns='jabber:client' type='groupchat'><body>hello</body></message>`,
			want:   Message{From: "othernick", Body: "hello", Delayed: false},
		},
		{
			name:   "real delayed stanza from live server",
			stanza: realDelayedMessageExample,
			want:   Message{From: "4f9d42e5", Body: "hello", Delayed: true},
		},
		{
			name:   "xep-0287 forwarded stanza is delayed",
			stanza: `<message from='testroom@conference.test.example.com/othernick' xmlns='jabber:client' type='groupchat'><forwarded xmlns='urn:xmpp:forward:0'><message from='n1@conference.test.example.com' type='groupchat'><body>old hello</body></message></forwarded></message>`,
			want:   Message{From: "othernick", Body: "old hello", Delayed: true},
		},
		{
			name:   "xml entities are unescaped",
			stanza: `<message from='testroom@conference.test.example.com/othernick' xmlns='jabber:client' type='groupchat'><body>a &amp; b &lt;c&gt;</body></message>`,
			want:   Message{From: "othernick", Body: "a & b <c>", Delayed: false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess, f := newTestSession(t)
			m := sess.Messages()

			f.inject(tt.stanza)
			select {
			case got := <-m:
				if got != tt.want {
					t.Errorf("Messages() = %+v, want %+v", got, tt.want)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timeout waiting for message")
			}
		})
	}
}

// TestSessionMessages_Filtering checks that filtered stanzas (self echo,
// non-chat, no body) are dropped, not delivered in place of real ones.
func TestSessionMessages_Filtering(t *testing.T) {
	sess, f := newTestSession(t)
	m := sess.Messages()

	// self echo (our bound nick is "abcdef01")
	f.inject(`<message from='testroom@conference.test.example.com/abcdef01' xmlns='jabber:client' type='groupchat'><body>own echo</body></message>`)
	// not a chat message at all
	f.inject(`<iq from='testroom@conference.test.example.com' id='123' xmlns='jabber:client' type='result'><x/></iq>`)
	// groupchat message without a body
	f.inject(`<message from='testroom@conference.test.example.com/othernick' xmlns='jabber:client' type='groupchat'><x xmlns='http://jabber.org/protocol/muc#user'/></message>`)

	// the first stanza actually delivered must be this live message
	f.inject(`<message from='testroom@conference.test.example.com/othernick' xmlns='jabber:client' type='groupchat'><body>after filters</body></message>`)

	select {
	case got := <-m:
		if got != (Message{From: "othernick", Body: "after filters", Delayed: false}) {
			t.Errorf("Messages() = %+v, filtered stanzas leaked", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for message")
	}
}

// TestSessionMessages_ClosedAfterSessionClose locks the goroutine cleanup:
// the channel must be closed once the session is closed.
func TestSessionMessages_ClosedAfterSessionClose(t *testing.T) {
	sess, f := newTestSession(t)
	m := sess.Messages()

	f.inject(`<message from='testroom@conference.test.example.com/othernick' xmlns='jabber:client' type='groupchat'><body>before close</body></message>`)
	select {
	case got := <-m:
		if got.Body != "before close" {
			t.Fatalf("Messages() = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for message")
	}

	_ = sess.Close()
	select {
	case _, ok := <-m:
		if ok {
			t.Error("expected channel to be closed after Session.Close()")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for channel close")
	}
}
