package gensetDevice

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/device"
	"github.com/koestler/go-iotdevice/v4/internal/genset"
)

const clockUpdateInterval = 500 * time.Millisecond

type Config interface {
	InputBindings() []Binding
	OutputBindings() []Binding

	PrimingTimeout() time.Duration
	CrankingTimeout() time.Duration
	StabilizingTimeout() time.Duration
	WarmUpTimeout() time.Duration
	WarmUpMinTime() time.Duration
	WarmUpTemp() float64
	EngineCoolDownTimeout() time.Duration
	EngineCoolDownMinTime() time.Duration
	EngineCoolDownTemp() float64
	EnclosureCoolDownTimeout() time.Duration
	EnclosureCoolDownMinTime() time.Duration
	EnclosureCoolDownTemp() float64

	EngineTempMin() float64
	EngineTempMax() float64
	AuxTemp0Min() float64
	AuxTemp0Max() float64
	AuxTemp1Min() float64
	AuxTemp1Max() float64

	SinglePhase() bool
	UMin() float64
	UMax() float64
	UAvgWindow() int
	FMin() float64
	FMax() float64
	FAvgWindow() int
	PMax() float64
	PTotMax() float64
}

type Binding interface {
	Name() string
	DeviceName() string
	RegisterName() string
}

type RegisterDbOfDeviceFunc func(deviceName string) (*dataflow.RegisterDb, bool)

type DeviceStruct struct {
	device.State
	gensetConfig Config

	commandStorage     *dataflow.ValueStorage
	registerDbOfDevice RegisterDbOfDeviceFunc
	controller         *genset.Controller

	// averages are only accessed from within the controller goroutine
	averages []*Average
}

func (d *DeviceStruct) newAverage(window int) *Average {
	a := NewAverage(window)
	d.averages = append(d.averages, a)
	return a
}

func (d *DeviceStruct) resetAverages() {
	for _, a := range d.averages {
		a.Reset()
	}
}

func NewDevice(
	deviceConfig device.Config,
	gensetConfig Config,
	stateStorage *dataflow.ValueStorage,
	commandStorage *dataflow.ValueStorage,
	registerDbOfDevice RegisterDbOfDeviceFunc,
) *DeviceStruct {
	return &DeviceStruct{
		State: device.NewState(
			deviceConfig,
			stateStorage,
		),
		gensetConfig:       gensetConfig,
		commandStorage:     commandStorage,
		registerDbOfDevice: registerDbOfDevice,
	}
}

func (d *DeviceStruct) Run(ctx context.Context) (err error, immediateError bool) {
	runCtx, runCtxCancel := context.WithCancel(ctx)
	defer runCtxCancel()

	dName := d.Config().Name()
	ss := d.StateStorage()

	initialState := genset.Off
	d.controller = genset.NewController(
		genset.Params{
			// Transition params
			PrimingTimeout:           d.gensetConfig.PrimingTimeout(),
			CrankingTimeout:          d.gensetConfig.CrankingTimeout(),
			StabilizingTimeout:       d.gensetConfig.StabilizingTimeout(),
			WarmUpTimeout:            d.gensetConfig.WarmUpTimeout(),
			WarmUpMinTime:            d.gensetConfig.WarmUpMinTime(),
			WarmUpTemp:               d.gensetConfig.WarmUpTemp(),
			EngineCoolDownTimeout:    d.gensetConfig.EngineCoolDownTimeout(),
			EngineCoolDownMinTime:    d.gensetConfig.EngineCoolDownMinTime(),
			EngineCoolDownTemp:       d.gensetConfig.EngineCoolDownTemp(),
			EnclosureCoolDownTimeout: d.gensetConfig.EnclosureCoolDownTimeout(),
			EnclosureCoolDownMinTime: d.gensetConfig.EnclosureCoolDownMinTime(),
			EnclosureCoolDownTemp:    d.gensetConfig.EnclosureCoolDownTemp(),

			// IO Check
			EngineTempMin: d.gensetConfig.EngineTempMin(),
			EngineTempMax: d.gensetConfig.EngineTempMax(),
			AuxTemp0Min:   d.gensetConfig.AuxTemp0Min(),
			AuxTemp0Max:   d.gensetConfig.AuxTemp0Max(),
			AuxTemp1Min:   d.gensetConfig.AuxTemp1Min(),
			AuxTemp1Max:   d.gensetConfig.AuxTemp1Max(),

			// Output Check
			SinglePhase: d.gensetConfig.SinglePhase(),
			UMin:        d.gensetConfig.UMin(),
			UMax:        d.gensetConfig.UMax(),
			FMin:        d.gensetConfig.FMin(),
			FMax:        d.gensetConfig.FMax(),
			PMax:        d.gensetConfig.PMax(),
			PTotMax:     d.gensetConfig.PTotMax(),
		},
		initialState,
		genset.Inputs{
			Time: time.Now(),
		},
	)

	var shutdownWg sync.WaitGroup

	// setup registers
	commandRegisters := addToRegisterDb(
		d.State.RegisterDb(), //nolint:staticcheck
		d.gensetConfig.SinglePhase(),
		d.gensetConfig.InputBindings(),
	)

	// send connected now, disconnected when this routine stops
	d.SetAvailable(true)
	defer func() {
		d.SetAvailable(false)
	}()

	// bind inputs
	// resolve all setters first so that an error cannot leave running subscriptions behind
	inputBindings := d.gensetConfig.InputBindings()
	d.averages = nil
	inputSetters := make([]func(*genset.Controller, dataflow.Value), len(inputBindings))
	for i, b := range inputBindings {
		name := b.Name()
		switch name {
		case "ArmSwitch", "CommandSwitch", "ResetSwitch":
			// bound switches are registered read-only in the register DB
			name += "RO"
		}
		setter, err := d.inpSetter(name)
		if err != nil {
			return fmt.Errorf("gensetDevice[%s]: input setter failed: %w", dName, err), true
		}
		inputSetters[i] = setter
	}
	commandSetters := make([]func(*genset.Controller, dataflow.Value), len(commandRegisters))
	for i, r := range commandRegisters {
		setter, err := d.inpSetter(r.Name())
		if err != nil {
			return fmt.Errorf("gensetDevice[%s]: input setter failed: %w", dName, err), true
		}
		commandSetters[i] = setter
	}

	for i, b := range inputBindings {
		deviceName := b.DeviceName()
		registerName := b.RegisterName()
		setter := inputSetters[i]
		sub := d.StateStorage().SubscribeSendInitial(runCtx, func(curr, prev dataflow.Value) bool {
			// do not deduplicate unchanged values, it's needed for Averaging registers
			return curr.DeviceName() == deviceName && curr.Register().Name() == registerName
		})

		shutdownWg.Go(func() {
			// routine will return when ctx of the subscription is cancelled
			for v := range sub.Drain() {
				setter(d.controller, v)
			}
		})
	}

	// setup command subscription
	{
		for i, r := range commandRegisters {
			registerName := r.Name()
			setter := commandSetters[i]
			_, sub := d.commandStorage.SubscribeReturnInitial(runCtx, func(curr, prev dataflow.Value) bool {
				return !prev.Equals(curr) && curr.DeviceName() == dName && curr.Register().Name() == registerName
			})

			shutdownWg.Go(func() {
				// routine will return when ctx of the subscription is cancelled
				for v := range sub.Drain() {
					log.Printf("gensetDevice[%s]: command %v", dName, v)
					setter(d.controller, v)
				}
			})
		}
	}

	// update clock
	shutdownWg.Go(func() {
		ticker := time.NewTicker(clockUpdateInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case t := <-ticker.C:
				d.controller.UpdateInputs(func(i genset.Inputs) genset.Inputs {
					i.Time = t
					return i
				})
			}
		}
	})

	// handle state updates
	lastState := initialState
	stateSent := false
	d.controller.OnStateUpdate = func(s genset.State) {
		if !stateSent || lastState != s.Node {
			stateSent = true
			lastState = s.Node
			if s.ErrorTrigger != nil {
				log.Printf("gensetDevice[%s]: state changed: %s, error trigger: %s", dName, s.Node, s.ErrorTrigger)
			} else {
				log.Printf("gensetDevice[%s]: state changed: %s", dName, s.Node)
			}
			ss.Fill(dataflow.NewEnumRegisterValue(dName, StateRegister, int(s.Node)))
		}
		ss.Fill(dataflow.NewTextRegisterValue(dName, StateChangedRegister, s.Changed.Format(time.RFC1123)))
		ss.Fill(dataflow.NewTextRegisterValue(dName, StateErrorTriggerRegister,
			func() string {
				if s.ErrorTrigger != nil {
					return s.ErrorTrigger.Error()
				}
				return ""
			}(),
		))
	}

	// handle output updates
	d.controller.OnOutputUpdate = func(o genset.Outputs) {
		// start averaging from scratch while the engine is off
		if !o.Ignition {
			d.resetAverages()
		}

		ss.Fill(dataflow.NewEnumRegisterValue(dName, IgnitionRegister, boolToOnOff(o.Ignition)))
		ss.Fill(dataflow.NewEnumRegisterValue(dName, StarterRegister, boolToOnOff(o.Starter)))
		ss.Fill(dataflow.NewEnumRegisterValue(dName, FanRegister, boolToOnOff(o.Fan)))
		ss.Fill(dataflow.NewEnumRegisterValue(dName, PumpRegister, boolToOnOff(o.Pump)))
		ss.Fill(dataflow.NewEnumRegisterValue(dName, LoadRegister, boolToOnOff(o.Load)))
		ss.Fill(dataflow.NewNumericRegisterValue(dName, TimeInStateRegister, o.TimeInState.Seconds()))
		ss.Fill(dataflow.NewEnumRegisterValue(dName, IoCheckRegister, boolToOnOff(o.IoCheck)))
		ss.Fill(dataflow.NewEnumRegisterValue(dName, OutputCheckRegister, boolToOnOff(o.OutputCheck)))
	}

	// bind outputs (by subscribing to the state storage which deduplicates unchanged values)
	for _, b := range d.gensetConfig.OutputBindings() {
		bindingName := b.Name()
		deviceName := b.DeviceName()
		registerName := b.RegisterName()
		sub := d.StateStorage().SubscribeSendInitial(runCtx, func(curr, prev dataflow.Value) bool {
			return !prev.Equals(curr) && curr.DeviceName() == dName && curr.Register().Name() == bindingName
		})
		getRegister := func() (reg dataflow.RegisterStruct, err error) {
			rdb, ok := d.registerDbOfDevice(deviceName)
			if !ok {
				return reg, fmt.Errorf("device %s not found", deviceName)
			}
			reg, ok = rdb.GetByName(registerName)
			if !ok {
				return reg, fmt.Errorf("output register %s not found", registerName)
			}
			return reg, nil
		}

		shutdownWg.Go(func() {
			for v := range sub.Drain() {
				r, err := getRegister()
				if err != nil {
					log.Printf("gensetDevice[%s]: output binding %s: %s", dName, bindingName, err)
					continue
				}
				newValue := dataflow.NewRegisterValue(deviceName, r, v)
				log.Printf("gensetDevice[%s]: set output binding: %s -> %s", dName, v, newValue)
				d.commandStorage.Fill(newValue)
			}
		})
	}

	// start the controller
	d.controller.Run()
	defer d.controller.End()

	// after context got cancelled, all goroutines will stop. Wait for that to finish
	shutdownWg.Wait()

	return nil, false
}

func (d *DeviceStruct) Model() string {
	return "Genset Controller"
}
