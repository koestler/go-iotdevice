package mqttClient

import (
	"log"
	"maps"
	"slices"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/koestler/go-iotdevice/v4/pkg/mqtttopic"
)

func (c *ClientStruct) runRouter(cm *autopaho.ConnectionManager) {
	routes := make(map[string]map[uint64]MessageHandler) // route -> routeId -> handler
	var connected bool

	for {
		select {
		case <-c.ctx.Done():
			return

		case cm = <-c.connectedChannel:
			topics := slices.Collect(maps.Keys(routes))
			c.enqueueSubscribe(cm, true, topics...)
			connected = true

		case r := <-c.retryChannel:
			topics := make([]string, 0, len(r.topics))
			for _, t := range r.topics {
				if _, ok := routes[t]; ok {
					topics = append(topics, t)
				}
			}
			c.enqueueBrokerOp(brokerOp{cm: r.cm, subscribe: true, topics: topics, attempt: r.attempt})

		case req := <-c.routeChannel:
			// add new route
			if req.handler != nil {
				handlers, exists := routes[req.route]
				if !exists {
					handlers = make(map[uint64]MessageHandler)
					routes[req.route] = handlers
				}
				// also subscribe again for an existing route, so the broker re-sends the retained message to the new handler
				if connected {
					c.enqueueSubscribe(cm, true, req.route)
				}

				handlers[req.id] = req.handler
				continue
			}

			// remove route
			handlers, ok := routes[req.route]
			if !ok {
				continue
			}
			if _, ok := handlers[req.id]; !ok {
				continue
			}

			delete(handlers, req.id)
			if len(handlers) > 0 {
				continue
			}

			// no handler left, unsubscribe
			delete(routes, req.route)
			if connected {
				c.enqueueSubscribe(cm, false, req.route)
			}

		case req := <-c.dispatchChannel:
			for route, handlers := range routes {
				if !mqtttopic.Match(route, req.topic) {
					continue
				}

				for _, h := range handlers {
					h(req)
				}
			}
		}
	}
}

func (c *ClientStruct) onPublishReceived(p paho.PublishReceived) (bool, error) {
	select {
	case <-c.ctx.Done(): // the router has stopped, drop the message
	case c.dispatchChannel <- Message{topic: p.Packet.Topic, payload: p.Packet.Payload}:
	}
	return true, nil
}

func (c *ClientStruct) onConnectionUp(cm *autopaho.ConnectionManager, connack *paho.Connack) {
	log.Printf("mqttClient[%s]: connection is up", c.cfg.Name())

	// hand over to the run routine which (re)subscribes all topics
	// a pending value belongs to an older connection, replace it
	select {
	case <-c.connectedChannel:
	default:
	}
	c.connectedChannel <- cm

	// Wake the publishing routine. Because we just emptied the channel, and it has a buffer of 1, this never blocks.
	select {
	case c.publishWake <- cm:
	default:
	}
}

func (c *ClientStruct) availabilityMsg(payload string) paho.Publish {
	mCfg := c.cfg.AvailabilityClient()

	return paho.Publish{
		QoS:     mCfg.Qos(),
		Topic:   c.cfg.AvailabilityClientTopic(),
		Payload: []byte(payload),
		Retain:  mCfg.Retain(),
	}
}
