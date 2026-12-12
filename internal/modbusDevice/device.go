package modbusDevice

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/device"
	"github.com/koestler/go-iotdevice/v4/internal/types"
)

const maxConsecutivePollFailures = 3

type pollFailures int

// handle returns the error if it is the maxConsecutivePollFailures-th failure in a row, nil otherwise.
// A nil err resets the counter.
func (f *pollFailures) handle(name string, err error) error {
	if err == nil {
		*f = 0
		return nil
	}
	*f++
	if int(*f) >= maxConsecutivePollFailures {
		return err
	}
	log.Printf("modbusDevice[%s]: poll failed (%d/%d), retrying: %s", name, *f, maxConsecutivePollFailures, err)
	return nil
}

type Config interface {
	Bus() string
	Kind() types.ModbusDeviceKind
	Address() byte
	RelayDescription(name string) string
	RelayOpenLabel(name string) string
	RelayClosedLabel(name string) string
	PollInterval() time.Duration
}

type Modbus interface {
	WriteRead(request []byte, responseBuf []byte) error
}

type DeviceStruct struct {
	device.State
	modbusConfig Config

	commandStorage *dataflow.ValueStorage
	modbus         Modbus
}

func NewDevice(
	deviceConfig device.Config,
	modbusConfig Config,
	modbus Modbus,
	stateStorage *dataflow.ValueStorage,
	commandStorage *dataflow.ValueStorage,
) *DeviceStruct {
	return &DeviceStruct{
		State: device.NewState(
			deviceConfig,
			stateStorage,
		),
		modbusConfig:   modbusConfig,
		commandStorage: commandStorage,
		modbus:         modbus,
	}
}

func (c *DeviceStruct) Run(ctx context.Context) (err error, immediateError bool) {
	switch c.modbusConfig.Kind() {
	case types.ModbusWaveshareRtuRelay8Kind:
		return runWaveshareRtuRelay8(ctx, c)
	case types.ModbusFinder7M38Kind:
		return runFinder7M38(ctx, c)
	default:
		return fmt.Errorf("unknown device kind: %s", c.modbusConfig.Kind().String()), true
	}
}

func (c *DeviceStruct) Model() string {
	return c.modbusConfig.Kind().String()
}
