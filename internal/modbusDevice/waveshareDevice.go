package modbusDevice

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
)

func runWaveshareRtuRelay8(ctx context.Context, c *DeviceStruct) (err error, immediateError bool) {
	runCtx, runCtxCancel := context.WithCancel(ctx)
	defer runCtxCancel()

	log.Printf("waveshareDevice[%s]: start waveshare RTU Relay 8 source", c.Name())

	// get software version
	if version, err := WaveshareReadSoftwareRevision(c.modbus.WriteRead, c.modbusConfig.Address()); err != nil {
		return fmt.Errorf("waveshareDevice[%s]: WaveshareReadSoftwareRevision failed: %w", c.Name(), err), true
	} else {
		log.Printf("waveshareDevice[%s]: source: version=%s", c.Name(), version)
	}

	// assign registers
	registers := c.getWaveshareRtuRelay8Registers()
	registers = dataflow.FilterRegisters(registers, c.Config().Filter())
	c.RegisterDb().AddStruct(registers...)

	if err := c.execPoll(registers); err != nil {
		return err, true
	}

	// send connected now, disconnected when this routine stops
	c.SetAvailable(true)
	defer func() {
		c.SetAvailable(false)
	}()

	// setup subscription to listen for updates of writable registers
	deviceName := c.Config().Name()
	_, commandSubscription := c.commandStorage.SubscribeReturnInitial(runCtx, func(curr, prev dataflow.Value) bool {
		return !prev.Equals(curr) && curr.DeviceName() == deviceName && !dataflow.IsNullRegisterValue(curr)
	})

	ticker := time.NewTicker(c.modbusConfig.PollInterval())
	defer ticker.Stop()
	var failures pollFailures
	for {
		select {
		case <-ctx.Done():
			return nil, false
		case <-ticker.C:
			if err := failures.handle(c.Name(), c.execPoll(registers)); err != nil {
				return err, false
			}
		case value, ok := <-commandSubscription.Drain():
			if !ok {
				return nil, false
			}
			c.execCommand(value)
		}
	}
}

func (c *DeviceStruct) execPoll(registers []dataflow.RegisterStruct) error {
	start := time.Now()

	// fetch registers
	state, err := WaveshareReadRelays(c.modbus.WriteRead, c.modbusConfig.Address())
	if err != nil {
		return fmt.Errorf("waveshareDevice[%s]: read failed: %w", c.Name(), err)
	}

	for _, register := range registers {
		value := 0
		if address, err := waveshareRtuRelay8RegisterAddress(register); err == nil {
			if state[address] {
				value = 1
			}
		}

		c.StateStorage().Fill(dataflow.NewEnumRegisterValue(
			c.Name(),
			register,
			value,
		))
	}

	if c.Config().LogDebug() {
		log.Printf(
			"waveshareDevice[%s]: registers fetched, took=%.3fs",
			c.Name(),
			time.Since(start).Seconds(),
		)
	}

	return nil
}

func (c *DeviceStruct) execCommand(value dataflow.Value) {
	if c.Config().LogDebug() {
		log.Printf(
			"waveshareDevice[%s]: value command: %s",
			c.Config().Name(), value.String(),
		)
	}

	enumValue, ok := value.(dataflow.EnumRegisterValue)
	if !ok {
		// unable to handle non enum value
		return
	}

	var command Command
	switch enumValue.EnumIdx() {
	case 0:
		command = RelayOpen
	case 1:
		command = RelayClose
	default:
		return
	}

	var relayNr uint16
	if address, err := waveshareRtuRelay8RegisterAddress(value.Register()); err != nil {
		if c.Config().LogDebug() {
			log.Printf("waveshareDevice[%s]: cannot get register address, register=%v, err: %s",
				c.Config().Name(),
				value.Register(), err,
			)
		}
		// unknown register
		return
	} else {
		relayNr = uint16(address)
	}

	if c.Config().LogDebug() {
		log.Printf(
			"waveshareDevice[%s]: write relayNr=%v, command: %v",
			c.Config().Name(), relayNr, command,
		)
	}

	if err := WaveshareWriteRelay(c.modbus.WriteRead, c.modbusConfig.Address(), relayNr, command); err != nil {
		log.Printf(
			"waveshareDevice[%s]: command write failed: %s",
			c.Config().Name(), err,
		)
	} else {
		// set the current state immediately after a successful write
		c.StateStorage().Fill(dataflow.NewEnumRegisterValue(
			c.Name(),
			value.Register(),
			enumValue.EnumIdx(),
		))

		if c.Config().LogDebug() {
			log.Printf("waveshareDevice[%s]: command request successful", c.Config().Name())
		}
	}

	// reset the command; this allows the same command (e.g. toggle) to be sent again
	c.commandStorage.Fill(dataflow.NewNullRegisterValue(c.Config().Name(), value.Register()))
}

func (c *DeviceStruct) getWaveshareRtuRelay8Registers() (registers []dataflow.RegisterStruct) {
	category := "Relays"
	registers = make([]dataflow.RegisterStruct, 0, 8)
	for i := uint16(0); i < 8; i += 1 {
		name := fmt.Sprintf("CH%d", i+1)

		description := c.modbusConfig.RelayDescription(name)
		enum := map[int]string{
			0: c.modbusConfig.RelayOpenLabel(name),
			1: c.modbusConfig.RelayClosedLabel(name),
		}

		r := dataflow.NewRegisterStruct(
			category, name, description,
			dataflow.EnumRegister,
			enum,
			"",
			int(i),
			true,
		)
		registers = append(registers, r)
	}

	return
}

var waveshareRtuRelay8AddrMatcher = regexp.MustCompile("^CH([0-9])$")

func waveshareRtuRelay8RegisterAddress(r dataflow.Register) (address int, err error) {
	matches := waveshareRtuRelay8AddrMatcher.FindStringSubmatch(r.Name())
	if matches == nil {
		return 0, errors.New("invalid registerName")
	}
	i, err := strconv.Atoi(matches[1])
	i -= 1 // CH1 has address 0
	return i, err
}
