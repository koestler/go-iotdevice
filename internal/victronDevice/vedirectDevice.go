package victronDevice

import (
	"context"
	"fmt"
	"log"
	"time"

	"errors"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-victron/vedirect"
	"github.com/koestler/go-victron/vedirectapi"
	"github.com/koestler/go-victron/veregister"
	"github.com/tarm/serial"
)

func runVedirect(ctx context.Context, c *DeviceStruct, output dataflow.Fillable) (err error, immediateError bool) {
	log.Printf("device[%s]: start vedirect source", c.Name())

	vedirectConfig := vedirect.Config{}

	if c.Config().LogComDebug() {
		vedirectConfig.DebugLogger = log.New(
			log.Writer(),
			fmt.Sprintf("device[%s]: vedirect: ", c.Name()),
			log.LstdFlags|log.Lmsgprefix,
		)
	}

	if ioLog := c.victronConfig.IoLog(); ioLog != "" {
		if logger, err := vedirectapi.NewFileLogger(ioLog); err != nil {
			log.Printf("device[%s]: cannot log io: %s", c.Name(), err)
		} else {
			defer logger.Close() //nolint:errcheck
			vedirectConfig.IoLogger = logger
		}
	}

	ioPort, err := serial.OpenPort(&serial.Config{
		Name:        c.victronConfig.Device(),
		Baud:        vedirect.BaudRate,
		ReadTimeout: 200 * time.Millisecond,
	})
	if err != nil {
		return fmt.Errorf("cannot open port %s: %w", c.victronConfig.Device(), err), true
	}

	// NewRegisterApi closes the port on failure
	api, err := vedirectapi.NewRegisterApi(ctx, ioPort, vedirectConfig)
	if err != nil {
		return err, true
	}
	defer func() {
		if err := api.Close(); err != nil {
			log.Printf("device[%s]: Close failed: %s", c.Name(), err)
		}
	}()

	// send connected now, disconnected when this routine stops
	c.SetAvailable(true)
	defer func() {
		c.SetAvailable(false)
	}()

	c.model = api.Product.String()
	log.Printf("device[%s]: source: connect to %s", c.Name(), c.model)

	// filter registers by skip list
	api.Registers.FilterRegister(func() func(r veregister.Register) bool {
		rf := dataflow.RegisterFilter(c.Config().Filter())
		return func(r veregister.Register) bool {
			return rf(r)
		}
	}())
	addToRegisterDb(c.RegisterDb(), api.Registers)

	nonStaticRegisters := api.Registers
	nonStaticRegisters.FilterRegister(func(r veregister.Register) bool {
		return !r.Static()
	})

	deviceName := c.Name()
	valueHandler := vedirectapi.ValueHandler{
		Number: func(v vedirectapi.NumberRegisterValue) {
			output.Fill(dataflow.NewNumericRegisterValue(
				deviceName,
				Register{v},
				v.Value(),
			))
		},
		Text: func(v vedirectapi.TextRegisterValue) {
			output.Fill(dataflow.NewTextRegisterValue(
				deviceName,
				Register{v},
				v.Value(),
			))
		},
		Enum: func(v vedirectapi.EnumRegisterValue) {
			output.Fill(dataflow.NewEnumRegisterValue(
				deviceName,
				Register{v},
				v.Value().Idx(),
			))
		},
		FieldList: func(v vedirectapi.FieldListValue) {
			output.Fill(dataflow.NewTextRegisterValue(
				deviceName,
				Register{v},
				v.CommaString(),
			))
		},
	}

	var lastFetch time.Time
	fetch := func(regs veregister.RegisterList) (took time.Duration, err error) {
		// log fetching intervals
		if c.Config().LogDebug() {
			log.Printf("device[%s]: start fetching, since(lastFetch)=%.3fs", deviceName, time.Since(lastFetch).Seconds())
			lastFetch = time.Now()
		}

		start := time.Now()

		// execute a ping before fetching to make sure the device is reachable
		// also this makes orientation in the io log easier
		if e := api.Vd.Ping(ctx); e != nil {
			err = fmt.Errorf("ping failed: %w", e)
			return
		}

		if e := api.StreamRegisterList(ctx, regs, valueHandler); e != nil {
			err = fmt.Errorf("fetching failed: %w", e)
			return
		}

		took = time.Since(start)

		if c.Config().LogDebug() {
			log.Printf("device[%s]: %d registers fetched, took=%.3fs", deviceName, regs.Len(), took.Seconds())
		}
		return
	}

	// fetch all registers
	if _, err := fetch(api.Registers); err != nil {
		return err, true
	}

	pollInterval := c.victronConfig.PollInterval()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, false
		case <-ticker.C:
			// run fetch whenever the ticker ticks
			// but when fetching took longer than pollInterval, fetch again immediately
			for {
				if took, err := fetch(nonStaticRegisters); err != nil {
					if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
						// do not return an error when the context is done
						err = nil
					}
					return err, false
				} else if took < pollInterval {
					break
				} else {
					// if there is an unused tick, consume it
					select {
					case <-ticker.C:
					default:
					}

					// reset ticker to pollInterval in case the next run is fast enough
					ticker.Reset(pollInterval)
				}
			}
		}
	}
}
