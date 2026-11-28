package device

import (
	"context"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
)

type Config interface {
	Name() string
	Filter() dataflow.RegisterFilterConf
	LogDebug() bool
	LogComDebug() bool
}

type Device interface {
	Name() string
	Config() Config
	RegisterDb() *dataflow.RegisterDb
	SubscribeAvailableSendInitial(ctx context.Context) (availChan <-chan bool)
	Model() string
	Run(ctx context.Context) (err error, immediateError bool)
}

type State struct {
	deviceConfig Config
	stateStorage *dataflow.ValueStorage
	registerDb   *dataflow.RegisterDb

	unavailableValue dataflow.Value
	availableValue   dataflow.Value
}

func NewState(deviceConfig Config, stateStorage *dataflow.ValueStorage) State {
	registerDb := dataflow.NewRegisterDb()
	registerDb.AddStruct(availabilityRegister)
	return State{
		deviceConfig: deviceConfig,
		stateStorage: stateStorage,
		registerDb:   registerDb,

		unavailableValue: dataflow.NewEnumRegisterValue(deviceConfig.Name(), availabilityRegister, 0),
		availableValue:   dataflow.NewEnumRegisterValue(deviceConfig.Name(), availabilityRegister, 1),
	}
}

func (c *State) Name() string {
	return c.deviceConfig.Name()
}

func (c *State) Config() Config {
	return c.deviceConfig
}

func (c *State) StateStorage() *dataflow.ValueStorage {
	return c.stateStorage
}

func (c *State) RegisterDb() *dataflow.RegisterDb {
	return c.registerDb
}

func (c *State) SetAvailable(v bool) {
	if v {
		c.stateStorage.Fill(c.availableValue)
	} else {
		c.stateStorage.Fill(c.unavailableValue)
	}
}

func (c *State) SubscribeAvailableSendInitial(ctx context.Context) <-chan bool {
	devName := c.Name()
	initialState, subscription := c.stateStorage.SubscribeReturnInitial(ctx, func(curr, prev dataflow.Value) bool {
		reg := curr.Register()
		return !prev.Equals(curr) &&
			curr.DeviceName() == devName &&
			reg.RegisterType() == dataflow.EnumRegister &&
			reg.Name() == AvailabilityRegisterName
	})

	avail, initialOk := c.getAvailableByState(initialState)
	availChan := make(chan bool)
	go func() {
		defer close(availChan)
		send := func(v bool) {
			select {
			case availChan <- v:
			case <-ctx.Done():
			}
		}
		if initialOk {
			send(avail)
		}
		for v := range subscription.Drain() {
			var updated bool
			avail, updated = c.updateAvailable(avail, v)
			if updated {
				send(avail)
			}
		}
	}()

	return availChan
}

func (c *State) getAvailableByState(state []dataflow.Value) (avail, ok bool) {
	devName := c.Name()
	for _, v := range state {
		if v.DeviceName() != devName {
			continue
		}
		if v.Equals(c.availableValue) {
			return true, true
		}
		if v.Equals(c.unavailableValue) {
			return false, true
		}
	}
	return false, false
}

func (c *State) updateAvailable(oldAvail bool, newValue dataflow.Value) (avail, updated bool) {
	if newValue.DeviceName() == c.Name() {
		if newValue.Equals(c.availableValue) {
			return true, true
		}
		if newValue.Equals(c.unavailableValue) {
			return false, true
		}
	}
	return oldAvail, false
}
