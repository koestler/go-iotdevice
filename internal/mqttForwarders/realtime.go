package mqttForwarders

import (
	"context"
	"encoding/json/v2"
	"log"
	"math"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/device"
	"github.com/koestler/go-iotdevice/v4/internal/mqttClient"
)

type RealtimeMessage struct {
	NumericValue *float64 `json:"NumVal,omitempty"`
	TextValue    *string  `json:"TextVal,omitempty"`
	EnumIdx      *int     `json:"EnumIdx,omitempty"`
}

// RealtimeNanMessage encodes a NaN number as an explicit "NumVal": null
type RealtimeNanMessage struct {
	NumericValue *float64 `json:"NumVal"`
}

func runRealtimeForwarder(
	ctx context.Context,
	cfg Config,
	dev device.Device,
	mc mqttClient.Client,
	storage *dataflow.ValueStorage,
	filterConf dataflow.RegisterFilterConf,
) {
	// start mqtt forwarder for realtime messages (send data as soon as it arrives)
	mCfg := cfg.Realtime()

	filter := createDeviceAndRegisterValueFilter(dev, filterConf)

	// immediate mode: Interval is set to zero
	// -> send values immediately when they change
	// delayed update mode: Interval > 0
	// -> have a timer, whenever it ticks, send the newest version of the changed numeric values (other values are still sent immediately)
	if mCfg.Interval() <= 0 {
		go realtimeImmediateModeRoutine(ctx, cfg, dev, mc, storage, filter)
	} else {
		go realtimeDelayedUpdateModeRoutine(ctx, cfg, dev, mc, storage, filter)
	}
}

func realtimeImmediateModeRoutine(
	ctx context.Context,
	cfg Config,
	dev device.Device,
	mc mqttClient.Client,
	storage *dataflow.ValueStorage,
	filter dataflow.ValueFilterFunc,
) {
	if cfg.LogDebug() {
		log.Printf(
			"mqttClient[%s]->device[%s]->realtime: start immediate mode",
			mc.Name(), dev.Name(),
		)
	}

	subscription := storage.SubscribeSendInitial(ctx, filter)
	// for loop ends when subscription is canceled and closes its output chan
	for value := range subscription.Drain() {
		publishRealtimeMessage(cfg, mc, dev.Name(), value)
	}
}

func realtimeDelayedUpdateModeRoutine(
	ctx context.Context,
	cfg Config,
	dev device.Device,
	mc mqttClient.Client,
	storage *dataflow.ValueStorage,
	filter dataflow.ValueFilterFunc,
) {
	realtimeInterval := cfg.Realtime().Interval()

	if cfg.LogDebug() {
		log.Printf(
			"mqttClient[%s]->device[%s]->realtime: start delayed update mode, send every %s",
			mc.Name(), dev.Name(), realtimeInterval,
		)
	}

	ticker := time.NewTicker(realtimeInterval)
	defer ticker.Stop()

	updates := make(map[string]dataflow.Value)

	subscription := storage.SubscribeSendInitial(ctx, filter)
	for {
		select {
		case value, ok := <-subscription.Drain():
			if !ok {
				return
			}
			if value.Register().RegisterType() == dataflow.NumberRegister {
				// new numeric value received, save the newest version per register name
				updates[value.Register().Name()] = value
			} else {
				// send immediately
				publishRealtimeMessage(cfg, mc, dev.Name(), value)
			}
		case <-ticker.C:
			if cfg.LogDebug() {
				log.Printf(
					"mqttClient[%s]->device[%s]->realtime: tick: send updates",
					mc.Name(), dev.Name(),
				)
			}
			for _, v := range updates {
				publishRealtimeMessage(cfg, mc, dev.Name(), v)
			}
			clear(updates)
		}
	}
}

func publishRealtimeMessage(cfg Config, mc mqttClient.Client, devName string, value dataflow.Value) {
	mCfg := cfg.Realtime()

	if cfg.LogDebug() {
		log.Printf(
			"mqttClient[%s]->device[%s]->realtime: send: %s",
			mc.Name(), devName, value,
		)
	}

	var msg any = convertValueToRealtimeMessage(value)
	if numeric, ok := value.(dataflow.NumericRegisterValue); ok && math.IsNaN(numeric.Value()) {
		// NaN is sent as an explicit null; the omitempty field would otherwise yield an empty object
		msg = RealtimeNanMessage{}
	}

	if payload, err := json.Marshal(msg); err != nil {
		log.Printf(
			"mqttClient[%s]->device[%s]->realtime: cannot generate message: %s",
			mc.Name(), devName, err,
		)
	} else {
		mc.Publish(
			cfg.RealtimeTopic(devName, value.Register().Name()),
			payload,
			mCfg.Qos(),
			mCfg.Retain(),
		)
	}
}

func convertValueToRealtimeMessage(value dataflow.Value) any {
	ret := RealtimeMessage{}

	if numeric, ok := value.(dataflow.NumericRegisterValue); ok {
		v := numeric.Value()
		ret.NumericValue = &v
	} else if text, ok := value.(dataflow.TextRegisterValue); ok {
		v := text.Value()
		ret.TextValue = &v
	} else if enum, ok := value.(dataflow.EnumRegisterValue); ok {
		v := enum.EnumIdx()
		ret.EnumIdx = &v
	}

	return ret
}
