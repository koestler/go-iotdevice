package mqttClient

import (
	"errors"
	"log"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/eclipse/paho.golang/paho/session"
	"github.com/koestler/go-iotdevice/v3/internal/queue"
)

// time to wait before retrying a message after an unexpected publish error
const publishRetryDelay = 50 * time.Millisecond

func (c *ClientStruct) enqueuePublish(p paho.Publish) {
	if c.publishBacklog.Enqueue(p) && c.cfg.LogDebug() {
		log.Printf("mqttClient[%s]: backlog full, oldest message dropped", c.cfg.Name())
	}
}

// runPublish lives as long as the client. After every (re)connection it announces the availability and then
// forwards the backlog until a publish fails because the connection is down.
// Waiting for the next element and for a reconnect happens in one select, so a reconnect is never missed
// even if the connection dropped while the backlog was empty.
func (c *ClientStruct) runPublish() {
	var cm *autopaho.ConnectionManager
	var dequeue <-chan queue.Element[paho.Publish] // nil (blocks forever) while the connection is down

	for {
		select {
		case <-c.ctx.Done():
			return
		case cm = <-c.publishWake:
			c.publishOnline(cm)
			dequeue = c.publishBacklog.Dequeue()
		case e, ok := <-dequeue:
			if !ok {
				return // backlog closed
			}
			if !c.publishElement(cm, e) {
				dequeue = nil // wait for the next publishWake
			}
		}
	}
}

// publishOnline bypasses the backlog so the availability is announced first and can never be dropped.
func (c *ClientStruct) publishOnline(cm *autopaho.ConnectionManager) {
	if !c.cfg.AvailabilityClient().Enabled() || c.cfg.ReadOnly() {
		return
	}
	msg := c.availabilityMsg(availabilityOnline)
	if _, err := cm.Publish(c.ctx, &msg); err != nil {
		log.Printf("mqttClient[%s]: error publishing online availability: %s", c.cfg.Name(), err)
	}
}

// publishElement forwards one backlog element to the broker and settles it.
// It returns false when the connection is down (or the client is shutting down) and publishing must pause.
func (c *ClientStruct) publishElement(cm *autopaho.ConnectionManager, e queue.Element[paho.Publish]) (proceed bool) {
	pr, err := cm.Publish(c.ctx, &e.Value)

	// message rejected by the client library, drop it
	if errors.Is(err, paho.ErrInvalidArguments) {
		log.Printf("mqttClient[%s]: invalid message, discarding: topic=%s: %s", c.cfg.Name(), e.Value.Topic, err)
		e.Next(true)
		return true
	}

	// message rejected by the broker, drop it
	if pr != nil && pr.ReasonCode >= 0x80 {
		log.Printf("mqttClient[%s]: message rejected by broker, discarding: topic=%s reason=%d: %v",
			c.cfg.Name(), e.Value.Topic, pr.ReasonCode, err,
		)
		e.Next(true)
		return true
	}

	// client disconnected (or shutting down): keep the message at the front and wait for the next publishWake
	if errors.Is(err, autopaho.ConnectionDownError) ||
		errors.Is(err, session.ErrNoConnection) ||
		errors.Is(err, paho.ErrConnectionLost) ||
		c.ctx.Err() != nil {
		if c.cfg.LogDebug() {
			log.Printf("mqttClient[%s]: connection down, pausing publish until reconnect", c.cfg.Name())
		}
		e.Next(false)
		return false
	}

	if err != nil {
		if c.cfg.LogDebug() {
			log.Printf("mqttClient[%s]: error during publish, keeping in backlog: %s", c.cfg.Name(), err)
		}
		e.Next(false)

		// avoid a busy loop when the error persists
		select {
		case <-c.ctx.Done():
			return false
		case <-time.After(publishRetryDelay):
		}
		return true
	}

	// successful publish: remove the message from the backlog
	e.Next(true)
	return true
}
