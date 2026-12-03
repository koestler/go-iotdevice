package mqttDevice

import (
	"context"
	"encoding/json/v2"
	"log"
	"math"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/mqttClient"
	"github.com/koestler/go-iotdevice/v4/internal/mqttForwarders"
)

func parseTelemetryPayload(payload []byte) (msg mqttForwarders.TelemetryMessage, err error) {
	err = json.Unmarshal(payload, &msg)
	return
}

func (f *forwarder) setupTelemetrySubscription(ctx context.Context, topic string) (remove func()) {
	if topic == "" {
		return func() {}
	}
	return f.Client.AddRoute(
		ctx,
		topic,
		telemetryHandler(
			f.Device.Config().LogDebug(),
			f.Device.Name(), f.Client.Name(),
			f.Device.RegisterDb().GetAll,
			f.Device.StateStorage(),
		),
	)
}

func telemetryHandler(
	logDebug bool,
	deviceName, clientName string,
	allRegisters func() []dataflow.RegisterStruct,
	fillable dataflow.Fillable,
) func(message mqttClient.Message) {
	return func(m mqttClient.Message) {
		telemetryMessage, err := parseTelemetryPayload(m.Payload())
		if err != nil {
			log.Printf("mqttDevice[%s]->mqttClient[%s]: cannot parse telemetry payload: %s", deviceName, clientName, err)
			return
		}

		// loop over all registers
		for _, register := range allRegisters() {
			switch register.RegisterType() {

			case dataflow.NumberRegister:
				if v, ok := telemetryMessage.NumericValues[register.Name()]; ok {
					val := math.NaN() // null means NaN
					if v.Value != nil {
						val = *v.Value
					}
					fillable.Fill(dataflow.NewNumericRegisterValue(deviceName, register, val))
				}
			case dataflow.TextRegister:
				if v, ok := telemetryMessage.TextValues[register.Name()]; ok {
					fillable.Fill(dataflow.NewTextRegisterValue(deviceName, register, v.Value))
				}
			case dataflow.EnumRegister:
				if v, ok := telemetryMessage.EnumValues[register.Name()]; ok {
					fillable.Fill(dataflow.NewEnumRegisterValue(deviceName, register, v.EnumIdx))
				}
			default:
				if logDebug {
					log.Printf("mqttDevice[%s]->mqttClient[%s]: unsupported register type in telemetry message registerName=%v",
						deviceName, clientName, register.Name(),
					)
				}
			}
		}
	}
}
