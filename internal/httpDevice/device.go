package httpDevice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/device"
	"github.com/koestler/go-iotdevice/v4/internal/types"
)

type Config interface {
	Url() *url.URL
	Kind() types.HttpDeviceKind
	Username() string
	Password() string
	PollInterval() time.Duration
	MaxRetries() int
}

type DeviceStruct struct {
	device.State
	httpConfig     Config
	registerFilter dataflow.RegisterFilterFunc

	commandStorage *dataflow.ValueStorage

	httpClient  *http.Client
	pollRequest *http.Request
	impl        Implementation

	sort map[string]int
}

func NewDevice(
	deviceConfig device.Config,
	httpConfig Config,
	stateStorage *dataflow.ValueStorage,
	commandStorage *dataflow.ValueStorage,
) *DeviceStruct {
	ds := &DeviceStruct{
		State: device.NewState(
			deviceConfig,
			stateStorage,
		),
		httpConfig:     httpConfig,
		registerFilter: dataflow.RegisterFilter(deviceConfig.Filter()),
		commandStorage: commandStorage,

		httpClient: &http.Client{
			// this tool is designed to serve devices running on the local network
			// -> use a relatively short timeout
			Timeout: time.Second,
		},

		sort: make(map[string]int),
	}

	// setup impl
	ds.impl = implementationFactory(ds)

	return ds
}

func (ds *DeviceStruct) Run(ctx context.Context) (err error, immediateError bool) {
	runCtx, runCtxCancel := context.WithCancel(ctx)
	defer runCtxCancel()

	// setup request
	if ds.pollRequest, err = ds.GetRequest(ds.impl.GetPath()); err != nil {
		return err, true
	}

	if ds.Config().LogDebug() {
		log.Printf("httpDevice[%s]: start polling, interval=%s", ds.Name(), ds.httpConfig.PollInterval())
	}

	execPoll := func() error {
		if err := ds.withRetry(runCtx, "poll", ds.poll); err != nil {
			return fmt.Errorf("httpDevice[%s]: error: %w", ds.Name(), err)
		} else {
			if ds.Config().LogDebug() {
				log.Printf("httpDevice[%s]: poll request successful", ds.Config().Name())
			}
		}
		return nil
	}
	if err := execPoll(); err != nil {
		return err, true
	}

	// send connected now, disconnected when this routine stops
	ds.SetAvailable(true)
	defer func() {
		ds.SetAvailable(false)
	}()

	// setup subscription to listen for updates of writable registers
	deviceName := ds.Config().Name()
	_, commandSubscription := ds.commandStorage.SubscribeReturnInitial(runCtx, func(curr, prev dataflow.Value) bool {
		return !prev.Equals(curr) && curr.DeviceName() == deviceName && !dataflow.IsNullRegisterValue(curr)
	})

	pollTicker := time.NewTicker(ds.httpConfig.PollInterval())
	defer pollTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, false
		case <-pollTicker.C:
			if err := execPoll(); err != nil {
				return err, false
			}
		case value := <-commandSubscription.Drain():
			if value != nil {
				ds.execCommand(runCtx, value)
			}
		}
	}
}

func (ds *DeviceStruct) GetRequest(path string) (request *http.Request, err error) {
	addr := ds.httpConfig.Url().JoinPath(path)
	request, err = http.NewRequest(http.MethodGet, addr.String(), nil)
	if err != nil {
		return
	}
	request.SetBasicAuth(ds.httpConfig.Username(), ds.httpConfig.Password())

	return
}

func (ds *DeviceStruct) getRegisterSort(category string) int {
	offset := ds.impl.GetCategorySort(category) * 100
	if count, ok := ds.sort[category]; !ok {
		ds.sort[category] = 1
		return offset
	} else {
		ds.sort[category] += 1
		return offset + count
	}
}

// poll fetches and handles the device status. Request errors are retryable, HandleResponse errors are not.
func (ds *DeviceStruct) poll() (err error, retry bool) {
	resp, err := ds.httpClient.Do(ds.pollRequest)
	if err != nil {
		return fmt.Errorf("GET %s failed: %w", ds.pollRequest.URL.String(), err), true
	}
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("cannot get response body: %w", err), true
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s failed with code: %d", ds.pollRequest.URL.String(), resp.StatusCode), true
	}

	if err := ds.impl.HandleResponse(body); err != nil {
		return err, false
	}

	return nil, false
}

const retryDelay = 200 * time.Millisecond

// withRetry executes fn and retries it up to MaxRetries times as long as fn fails and reports retry=true,
// waiting retryDelay between attempts.
// It returns nil on the first success or the last error once fn reports a non-retryable error,
// all attempts failed or ctx is done.
func (ds *DeviceStruct) withRetry(ctx context.Context, what string, fn func() (err error, retry bool)) (err error) {
	maxRetries := ds.httpConfig.MaxRetries()
	for attempt := range maxRetries + 1 {
		if attempt > 0 {
			log.Printf(
				"httpDevice[%s]: %s failed, retry %d/%d: %s",
				ds.Name(), what, attempt, maxRetries, err,
			)
			select {
			case <-ctx.Done():
				return err
			case <-time.After(retryDelay):
			}
		}
		var retry bool
		if err, retry = fn(); err == nil || !retry {
			return err
		}
	}
	return err
}

func (ds *DeviceStruct) execCommand(ctx context.Context, value dataflow.Value) {
	// reset the command (also on failure); this allows the same command (e.g. toggle) to be sent again
	defer ds.commandStorage.Fill(dataflow.NewNullRegisterValue(ds.Config().Name(), value.Register()))

	if ds.Config().LogDebug() {
		log.Printf(
			"httpDevice[%s]: command: %s",
			ds.Name(), value.String(),
		)
	}
	request, onSuccess, err := ds.impl.CommandValueRequest(value)
	if err != nil {
		log.Printf(
			"httpDevice[%s]: command request generation failed: %s",
			ds.Name(), err,
		)
		return
	}

	request.URL = ds.httpConfig.Url().JoinPath(request.URL.String())
	request.SetBasicAuth(ds.httpConfig.Username(), ds.httpConfig.Password())

	if err := ds.withRetry(ctx, "command", func() (error, bool) { return ds.sendCommand(request) }); err != nil {
		log.Printf(
			"httpDevice[%s]: command failed: %s",
			ds.Name(), err,
		)
		return
	}

	if ds.Config().LogDebug() {
		log.Printf("httpDevice[%s]: command request successful", ds.Config().Name())
	}
	onSuccess()
}

// sendCommand sends the command request. Since commands are not necessarily idempotent (e.g. pulse),
// only errors where the request clearly never reached the device are retryable.
func (ds *DeviceStruct) sendCommand(request *http.Request) (err error, retry bool) {
	// rewind the body since a previous attempt may have consumed it
	if request.GetBody != nil {
		body, err := request.GetBody()
		if err != nil {
			return fmt.Errorf("cannot reset request body: %w", err), false
		}
		request.Body = body
	}

	resp, err := ds.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("request failed: %w", err), isDialError(err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("request failed with code: %d", resp.StatusCode), false
	}

	if _, err = io.ReadAll(resp.Body); err != nil {
		return fmt.Errorf("cannot read body: %w", err), false
	}

	return nil, false
}

// isDialError reports whether err happened while establishing the connection (e.g. DNS failure,
// connection refused, connect timeout), i.e. no request was sent to the device.
func isDialError(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

func (ds *DeviceStruct) addIgnoreRegister(
	category, registerName, description, unit string,
	registerType dataflow.RegisterType,
	enum map[int]string,
	writable bool,
) dataflow.Register {
	// check if this register exists already and the properties are still the same
	if r, ok := ds.RegisterDb().GetByName(registerName); ok {
		if r.Category() == category &&
			r.Description() == description &&
			r.RegisterType() == registerType &&
			r.Unit() == unit {
			return r
		}
	}

	// create new register
	sort := ds.getRegisterSort(category)
	r := dataflow.NewRegisterStruct(
		category,
		registerName,
		description,
		registerType,
		enum,
		unit,
		sort,
		writable,
	)

	// check if register is on ignore list
	if !ds.registerFilter(r) {
		return nil
	}

	// add the register into the list
	ds.RegisterDb().Add(r)

	return r
}

func (ds *DeviceStruct) Model() string {
	return ds.httpConfig.Kind().String()
}
