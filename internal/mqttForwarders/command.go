package mqttForwarders

import (
	"context"
	"encoding/json/v2"
	"log"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/device"
	"github.com/koestler/go-iotdevice/v4/internal/mqttClient"
)

type CommandMessage struct {
	NumericValue *float64 `json:"NumVal,omitempty"`
	TextValue    *string  `json:"TextVal,omitempty"`
	EnumIdx      *int     `json:"EnumIdx,omitempty"`
}

func runCommandForwarder(
	ctx context.Context,
	cfg Config,
	dev device.Device,
	mc mqttClient.Client,
	commandStorage *dataflow.ValueStorage,
	filterConf dataflow.RegisterFilterConf,
) {
	filter := createWritableAndRegisterValueFilter(filterConf)
	go commandRoutine(ctx, cfg, dev, mc, commandStorage, filter)
}

func commandRoutine(
	ctx context.Context,
	cfg Config,
	dev device.Device,
	mc mqttClient.Client,
	commandStorage *dataflow.ValueStorage,
	filter dataflow.RegisterFilterFunc,
) {
	regSubscription := dev.RegisterDb().Subscribe(ctx, filter)

	removes := make(map[string]func()) // register name -> remove of its route
	defer func() {
		for _, remove := range removes {
			remove()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case reg, ok := <-regSubscription:
			if !ok {
				return
			}
			remove := setupCommandSubscription(ctx, cfg, dev, mc, commandStorage, reg)

			// the register changed: replace the route that still holds the stale register
			if old, exists := removes[reg.Name()]; exists {
				old()
			}
			removes[reg.Name()] = remove
		}
	}
}

func setupCommandSubscription(
	ctx context.Context,
	cfg Config,
	dev device.Device,
	mc mqttClient.Client,
	commandStorage *dataflow.ValueStorage,
	register dataflow.Register,
) (remove func()) {
	topic := cfg.CommandTopic(dev.Name(), register.Name())
	logDebug := cfg.LogDebug()

	if logDebug {
		log.Printf("mqttClient[%s]->device[%s]->command: subscribe to topic=%s", mc.Name(), dev.Name(), topic)
	}

	deviceName := dev.Name()

	return mc.AddRoute(ctx, topic, func(m mqttClient.Message) {
		msg, err := parseCommandMessagePayload(m.Payload())
		if err != nil {
			log.Printf("mqttClient[%s]->device[%s]->command: cannot parse message: %s", mc.Name(), dev.Name(), err)
			return
		}

		switch register.RegisterType() {
		case dataflow.NumberRegister:
			if v := msg.NumericValue; v != nil {
				rv := dataflow.NewNumericRegisterValue(deviceName, register, *v)
				commandStorage.Fill(rv)
				if logDebug {
					log.Printf("mqttClient[%s]->device[%s]->command: received NumericValue: %s", mc.Name(), dev.Name(), rv.String())
				}
				return
			}
		case dataflow.TextRegister:
			if v := msg.TextValue; v != nil {
				rv := dataflow.NewTextRegisterValue(deviceName, register, *v)
				commandStorage.Fill(rv)
				if logDebug {
					log.Printf("mqttClient[%s]->device[%s]->command: received TextValue: %s", mc.Name(), dev.Name(), rv.String())
				}
				return
			}
		case dataflow.EnumRegister:
			if v := msg.EnumIdx; v != nil {
				if _, ok := register.Enum()[*v]; !ok {
					log.Printf("mqttClient[%s]->device[%s]->command: invalid enum index %d for register %s", mc.Name(), dev.Name(), *v, register.Name())
					return
				}
				rv := dataflow.NewEnumRegisterValue(deviceName, register, *v)
				commandStorage.Fill(rv)
				if logDebug {
					log.Printf("mqttClient[%s]->device[%s]->command: received EnumIdx: %s", mc.Name(), dev.Name(), rv.String())
				}
				return
			}
		}

		log.Printf("mqttClient[%s]->device[%s]->command: invalid command message: %#v", mc.Name(), dev.Name(), msg)
	})
}

func parseCommandMessagePayload(payload []byte) (msg CommandMessage, err error) {
	err = json.Unmarshal(payload, &msg)
	return
}
