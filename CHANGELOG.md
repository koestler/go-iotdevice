# Changelog

## 4.1.0
* genset: Phase Power P1 -> Load P1
* httpDevice: retry failed poll requests and commands that never reached the device up to MaxRetries times (default 3)
* httpDevice: when a device restarts, send all commands that arrived while the device was unavailable

## 4.0.3
* Revert: ModbusDevice: only fail the device on the 3rd consecutive failure

## 4.0.2
* ModbusDevice: only fail the device on the 3rd consecutive failure
* GensetDevice
  * log ErrorTrigger
  * treat null numeric inputs (temperatures, voltages, power, frequency) as NaN
  * cranking: a positive output check takes precedence over the cranking timeout
  * reset averages when the engine is off

## 4.0.1
* Fix handling of nan numeric values (introduced with the go-victron library bump)

## 4.0.0
* update install docs
* fixed various spelling and grammar issues in docs and code
* restructure go code in the repository, be explicit which packages are internal
* drop mem / cpu profile to disk options (should be served via an http metric endpoint instead)
* initial logging of config: redact secrets
* genset: report invalid input bindings during the config check
* bugfixes:
  * httpServer: honor LogRequests config variable
  * httpServer: do not set cache control public for authenticated register lists
  * httpServer: set Vary: Accept-Encoding for gzip responses
  * validate enum indexes for commands (http and mqtt)
  * fix two race and two deadlock conditions in the command and value storage that happen when devices are closed
  * fix various error messages and logging
  * config: do not panic when an MQTT device is referenced that does not exist
  * genset: fix bug that caused too many registers to be controllable
  * genset: compute average correctly when values do not change
  * genset: improve handling of unavailable devices, NaN values
  * fix nil pointer panics when a referenced device or mqtt client is not available
  * fix race conditions in shutdown mechanism
  * mqtt client: fix panic when logging messages with payload < 80 bytes
  * Home Assistant discovery: fix bug in some enum templates
  * ShellyEM3: fix register type mismatch for boolean registers
  * http patch: reject requests for registers that are not in the view's register filter
  * http server: correctly escape etag, handle lists of etags
  * gpio / http devices: reset command on failure
  * gpio device: hold output lines until Run returns, otherwise the kernel releases the outputs
* Finder 7M38: update and slightly fix register definitions using the newest datasheet
* remove jsoniter and use stdlib (prefer smaller binary over slightly less cpu time), json encoding is now case-sensitive
* internal refactoring: value storage does not deduplicate values anymore, instead it is done as a filter of the subscription
* mqtt device: handle case where struct messages change, resubscribe to new topics

## 3.13.0
* config: make docs path configurable via `HttpServer->DocsPath`
* add debian packaging

## 3.12.0
* genset: more verbose error reason

## 3.11.0
* bump frontend version

## 3.10.1
* bump go version, bump various libs
* mqttClient: replace deprecated reconnect delay configuration

## 3.10.0
* httpServer: expired / invalid token must return 401 not 403
* bump frontend to v2.2.0

## 3.9.1
* httpServer: refactor middlewares
* httpServer: fix gzip middleware: do not gzip when in frontend proxy mode
* httpServer: print size in log in human-readable format

## 3.9.0
* httpServer:
  * remove dependency on gin and use http.ServeMux instead.
    This reduced the binary size from 34M to 14M. 
  * add extensive tests

## 3.8.0
* genset: add stabilizing state between cranking and warm up.
  This allows the frequency / voltage to go out of the defined tolerance for a short time after cranking.
* genset: add ErrTrigger state variable

## 3.7.2
* bump go-victron to v0.2.1:
  veregister: filter unavailable ProductRevision and Description registers for BMV700,BMV702,BMV700H

## 3.7.1
* bugfix: finder7M38: do not publish register list when device is unavailable

## 3.7.0
* refactor http server: do not depend on devicePool directly, use RegisterDbOfDeviceFunc instead
* genset:
  * respect output bindings
  * switch the configuration structure of bindings
* upgrade from golang-jwt/jwt to golang-jwt/jwt/v5
* refactor websocket server
  * remove unused "op" in output Message
  * simplify send timer and send messages (if available) at fixed intervals of 250 ms
  * add a send timeout of 5s for websocket messages
  * really make sure that the ws sender never stalls the state storage
* tests: remove dependency on google/go-cmp

## 3.6.1
* genset
  * Change register names L[0-2] -> P[1-3] (to align with Finder7M38)

## 3.6.0
* go-victron: add solar load registers for 10/15/20A solar chargers.
* Bump dependencies

## 3.5.1
* Fix gpioDevice: handle case when no inputs or no outputs are configured
* Bump dependencies

## 3.5.0
* Add gpio device

## 3.4.0
* Add prototype of new generator set device.
* Fix a bug with VE.Direct solar chargers with Panel current 10A/15A/20A. Now they are working with default configuration.
  Before, they ran into an error because the Panel current register does not exist.
* Bump various dependencies.
