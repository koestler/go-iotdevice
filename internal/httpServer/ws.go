package httpServer

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/mileusna/useragent"

	"github.com/coder/websocket"
)

const wsSendTimeout = 5 * time.Second
const wsSendInterval = 250 * time.Millisecond

// registers / values maps use deviceName as the first dimension and registerName as the second dimension.
type outputMessage struct {
	Registers map[string]map[string]registerResponse `json:"registers,omitempty"`
	Values    map[string]map[string]valueResponse    `json:"values,omitempty"`
}

type authMessage struct {
	AuthToken string `json:"authToken"`
}

// setupValuesWs godoc
// @Summary Realtime values websocket
// @Description Websocket that sends all registers and values initially and sends updates of changed values subsequently.
// @Description Every text message sent by the server is one JSON object of type outputMessage.
// @Description The websocket is not authenticated by a header. For views that are not public, the client must send
// @Description the text message {"authToken":"<jwt>"} (a token as returned by the login endpoint) after connecting.
// @Description The server only starts sending values after a valid token of an allowed user was received.
// @Param viewName path string true "View name as provided by the config endpoint"
// @Produce json
// @Success 101 {object} outputMessage "Switching protocols; afterwards the server sends a stream of outputMessage objects"
// @Router /views/{viewName}/ws [get]
func setupValuesWs(mux *http.ServeMux, env *Environment) {
	// add dynamic routes
	for _, view := range env.Views {
		pattern := "GET /api/v2/views/" + view.Name() + "/ws"

		mux.Handle(pattern, wsHandler(env, view, pattern))
		if env.Config.LogConfig() {
			log.Printf("httpServer: %s -> setup websocket for view", pattern)
		}
	}
}

func wsHandler(env *Environment, view ViewConfig, pattern string) http.HandlerFunc {
	logPrefix := fmt.Sprintf("httpServer: %s", pattern)
	viewFilter := getViewValueFilter(view.Devices())

	return func(w http.ResponseWriter, r *http.Request) {
		var websocketAcceptOptions = websocket.AcceptOptions{
			CompressionMode: websocket.CompressionContextTakeover,
		}

		ua := useragent.Parse(r.Header.Get("User-Agent"))
		if env.Config.LogDebug() {
			log.Printf("%s: User-Agent: %s", logPrefix, r.Header.Get("User-Agent"))
		}
		if ua.IsIOS() || ua.IsSafari() {
			// Safari is known to not work with fragmented compressed websockets
			// disable compression as a workaround
			if env.Config.LogDebug() {
				log.Printf("%s: ios/safari detected, disable compression", logPrefix)
			}
			websocketAcceptOptions = websocket.AcceptOptions{
				CompressionMode: websocket.CompressionDisabled,
			}
		}

		conn, err := websocket.Accept(w, r, &websocketAcceptOptions)
		if err != nil {
			log.Printf("%s: error during upgrade: %s", logPrefix, err)
			return
		}
		defer func() {
			err := conn.CloseNow()
			if env.Config.LogDebug() {
				log.Printf("%s: error during close: %s", logPrefix, err)
			}
		}()
		if env.Config.LogDebug() {
			log.Printf("%s: connection established to %s", logPrefix, r.RemoteAddr)
		}

		senderCtx, senderCancel := context.WithCancel(r.Context())
		defer senderCancel()

		startValueSenderOnce := sync.OnceFunc(func() {
			startValuesSender(senderCtx, env, viewFilter, conn, logPrefix)
		})

		if view.IsPublic() {
			// do not wait for auth message, start sender immediately
			startValueSenderOnce()
		}

		for {
			mt, msg, err := conn.Read(r.Context())
			if err != nil {
				if env.Config.LogDebug() {
					log.Printf("%s: read error: %s", logPrefix, err)
				}
				return
			} else if env.Config.LogDebug() {
				log.Printf("%s: message received: mt=%d, msg=%s", logPrefix, mt, msg)
			}

			if mt == websocket.MessageText {
				var authMsg authMessage
				if err := json.Unmarshal(msg, &authMsg); err == nil {
					if user, err := checkToken(authMsg.AuthToken, env.Authentication.JwtSecret()); err == nil {
						log.Printf("httpServer: %s: user=%s authenticated", pattern, user)
						if isViewAuthenticatedByUser(view, user, true) {
							startValueSenderOnce()
						}
					}
				}
			}
		}
	}
}

func startValuesSender(
	ctx context.Context,
	env *Environment,
	viewFilter dataflow.ValueFilterFunc,
	conn *websocket.Conn,
	logPrefix string,

) {
	if env.Config.LogDebug() {
		log.Printf("%s: start value sender", logPrefix)
		defer log.Printf("%s: tx routine closed", logPrefix)
	}

	pv := &packedValues{
		registers: make(map[string]map[string]registerResponse),
		values:    make(map[string]map[string]valueResponse),
	}

	// subscribe to the storage and update the packed values
	go func() {
		subscription := env.StateStorage.SubscribeSendInitial(ctx, viewFilter)

		sentRegisters := make(map[string]map[string]registerResponse)

		// this loop must never block long. Otherwise, the stateStorage is stalled.
		for v := range subscription.Drain() {
			pv.mu.Lock()

			// only append registers, if it was not sent before
			if append2DRegisterResponse(sentRegisters, v) {
				append2DRegisterResponse(pv.registers, v)
			}
			append2DValueResponse(pv.values, v)
			pv.mu.Unlock()
		}
	}()

	// send the packed values to the websocket connection
	go func() {
		ticker := time.NewTicker(wsSendInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				msg, err := pv.encodeAndReset()
				if err != nil {
					log.Printf("%s: error while encoding values: %s", logPrefix, err)
					continue
				}
				if msg == nil {
					continue
				}

				err = writeMessage(ctx, conn, msg)
				if err != nil {
					log.Printf("%s: error while sending values: %s", logPrefix, err)
				}
			}
		}
	}()
}

func writeMessage(ctx context.Context, conn *websocket.Conn, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, wsSendTimeout)
	defer cancel()

	return conn.Write(ctx, websocket.MessageText, msg)
}

type packedValues struct {
	mu        sync.Mutex
	registers map[string]map[string]registerResponse
	values    map[string]map[string]valueResponse
}

func (pv *packedValues) encodeAndReset() (msg []byte, err error) {
	pv.mu.Lock()
	defer pv.mu.Unlock()

	if len(pv.registers) == 0 && len(pv.values) == 0 {
		return nil, nil // nothing to send
	}

	defer clear(pv.registers)
	defer clear(pv.values)

	om := outputMessage{
		Registers: pv.registers,
		Values:    pv.values,
	}

	return json.Marshal(om)
}
