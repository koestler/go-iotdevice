package mqttClient

import (
	"errors"
	"log"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/eclipse/paho.golang/paho/session"
)

const (
	subscribeMaxAttempts = 5
	subscribeRetryDelay  = 5 * time.Second
)

// enqueueSubscribe never blocks; the operation is executed later by runSubscribe in the order they were enqueued.
func (c *ClientStruct) enqueueSubscribe(cm *autopaho.ConnectionManager, subscribe bool, topics ...string) {
	c.enqueueBrokerOp(brokerOp{cm: cm, subscribe: subscribe, topics: topics})
}

func (c *ClientStruct) enqueueBrokerOp(op brokerOp) {
	if op.cm == nil || len(op.topics) == 0 {
		return
	}
	c.subscribeBacklog.PushBack(op)

	select {
	case c.subscribeWake <- struct{}{}:
	default: // a pending wake-up is enough
	}
}

// runSubscribe executes the broker operations one at a time.
// The calls block until acknowledged, which needs the router to keep delivering, so runRouter must never do them inline.
func (c *ClientStruct) runSubscribe() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.subscribeWake:
		}

		for {
			e := c.subscribeBacklog.Front()
			if e == nil {
				break
			}
			op := c.subscribeBacklog.Remove(e)
			if c.ctx.Err() != nil {
				return
			}
			c.execSubscribe(op)
		}
	}
}

func (c *ClientStruct) execSubscribe(op brokerOp) {
	if !op.subscribe {
		log.Printf("mqttClient[%s]: unsubscribing from topics: %v", c.cfg.Name(), op.topics)

		if _, err := op.cm.Unsubscribe(c.ctx, &paho.Unsubscribe{Topics: op.topics}); err != nil {
			log.Printf("mqttClient[%s]: failed to unsubscribe: %s", c.cfg.Name(), err)
		}
		return
	}

	log.Printf("mqttClient[%s]: subscribing to topics: %v", c.cfg.Name(), op.topics)

	opts := make([]paho.SubscribeOptions, 0, len(op.topics))
	for _, t := range op.topics {
		opts = append(opts, paho.SubscribeOptions{Topic: t, QoS: byte(1)})
	}
	sa, err := op.cm.Subscribe(c.ctx, &paho.Subscribe{Subscriptions: opts})
	if err == nil {
		return
	}
	log.Printf("mqttClient[%s]: failed to subscribe: %s", c.cfg.Name(), err)

	// a lost connection is handled by the resubscription after reconnecting; invalid requests never succeed
	if c.ctx.Err() != nil ||
		errors.Is(err, autopaho.ConnectionDownError) ||
		errors.Is(err, session.ErrNoConnection) ||
		errors.Is(err, paho.ErrConnectionLost) ||
		errors.Is(err, paho.ErrInvalidArguments) ||
		op.attempt+1 >= subscribeMaxAttempts {
		return
	}

	// only retry the topics which failed
	failed := op.topics
	if sa != nil && len(sa.Reasons) == len(op.topics) {
		failed = failed[:0:0]
		for i, rc := range sa.Reasons {
			if rc >= 0x80 {
				failed = append(failed, op.topics[i])
			}
		}
	}

	// the router drops topics which are no longer wanted
	retry := subscribeRetry{cm: op.cm, topics: failed, attempt: op.attempt + 1}
	time.AfterFunc(subscribeRetryDelay, func() {
		select {
		case <-c.ctx.Done():
		case c.retryChannel <- retry:
		}
	})
}
