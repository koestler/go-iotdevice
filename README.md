# go-iotdevice
[![Audit & Test](https://github.com/koestler/go-iotdevice/actions/workflows/audit.yml/badge.svg)](https://github.com/koestler/go-iotdevice/actions/workflows/audit.yml)
[![Docker Image CI](https://github.com/koestler/go-iotdevice/actions/workflows/docker-image.yml/badge.svg?branch=main)](https://github.com/koestler/go-iotdevice/actions/workflows/docker-image.yml)
[![Debian Package](https://github.com/koestler/go-iotdevice/actions/workflows/deb-package.yml/badge.svg)](https://github.com/koestler/go-iotdevice/actions/workflows/deb-package.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/koestler/go-iotdevice/v4.svg)](https://pkg.go.dev/github.com/koestler/go-iotdevice/v4)

This tool reads values from various IoT devices like solar chargers directly connected by USB
or relay boards connected by ethernet and publishes those on [MQTT](http://mqtt.org/) servers.

Additionally, a REST- and websocket-API and a [web frontend](https://github.com/koestler/js-iotdevice)
are made available via an internal http server.

![Device overview](https://raw.githubusercontent.com/koestler/go-iotdevice-docs/main/external-overview.png)

The tool does not store any historical data. Instead,
[go-mqtt-to-influx](https://github.com/koestler/go-mqtt-to-influx) can be used to write
to an [Influx Database](https://github.com/influxdata/influxdb). [Grafana](https://grafana.com/)
can be used to easily create custom dashboards showing the data.

The tool was written with the following two scenarios in mind:
* An off-grid holiday home installation running two batteries with
  Victron Energy [SmartSolar](https://www.victronenergy.com/solar-charge-controllers/smartsolar-150-35) / 
  [SmartShunt](https://www.victronenergy.com/battery-monitors/smart-battery-shunt) for solar and battery monitoring, 
 and a [Shelly 3EM](https://www.shelly.cloud/en-ch/products/product-overview/shelly-3-em) for generator power monitoring.
 The tool runs on a single [Raspberry Pi Zero 2 W](https://www.raspberrypi.com/products/raspberry-pi-zero-2-w/).
* Remote control of a generator set using a [Teracom TCW241](https://www.teracomsystems.com/ethernet/ethernet-io-module-tcw241/)
  for start/stop and temperature monitoring. Control is integrated into [Home Assistant](https://www.home-assistant.io/)
  via MQTT.

## Supported protocols and devices

The tool currently implements the following devices, which are all used in an active project of mine.
However, it is made to be extended. Feel free to send pull requests or 
[create an issue](https://github.com/koestler/go-iotdevice/issues).

| Configuration section              | Kind=              | Name                                                                                                                                                                                                                                               | State                              | 
|------------------------------------|--------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|------------------------------------|
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy [BlueSolar MPPT](https://www.victronenergy.com/solar-charge-controllers/mppt7510) (different versions)                                                                                                                              | production ready                   |
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy [SmartSolar MPPT](https://www.victronenergy.com/solar-charge-controllers/smartsolar-150-35) (different versions)                                                                                                                    | production ready                   |
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy Battery Monitor [BMV 700](https://www.victronenergy.com/battery-monitors/bmv-700)                                                                                                                                                   | production ready                   |
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy Battery Monitor [BMV 702](https://www.victronenergy.com/battery-monitors/bmv-702)                                                                                                                                                   | production ready                   |
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy Battery Monitor [BMV-712 Smart](https://www.victronenergy.com/battery-monitors/bmv-712-smart)                                                                                                                                       | production ready                   |
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy [SmartShunt](https://www.victronenergy.com/battery-monitors/smart-battery-shunt)                                                                                                                                                    | production ready                   |
| [VictronDevices](#victron-devices) | Vedirect           | Victron Energy [Phoenix Inverter](https://www.victronenergy.com/inverters)                                                                                                                                                                         | production ready                   |
| [VictronDevices](#victron-devices) | Vebus              | Victron Energy [Multiplus](https://www.victronenergy.com/inverters-chargers/multiplus-12v-24v-48v-800va-3kva)                                                                                                                                      | in development, see v3vebus branch |
| [ModbusDevices](#modbus-devices)   | WaveshareRtuRelay8 | [Waveshare Industrial Modbus RTU 8-ch Relay Module](https://www.waveshare.com/modbus-rtu-relay.htm)                                                                                                                                                | production ready                   |
| [ModbusDevices](#modbus-devices)   | Finder7M38         | [Finder TYPE 7M.38 - bi-directional multi-functional energy meters](https://www.findernet.com/en/uk/series/7m-series-smart-energy-meters/type/type-7m-38-three-phase-multi-function-bi-directional-energy-meters-with-backlit-matrix-lcd-display/) | production ready                   |
| [GpioDevices](#gpio-devices)       |                    | Raspberry Pi General Purpose IO Pins. E.g. used for [Waveshare Industrial 6-ch Relay Module for Raspberry Pi Zero](https://www.waveshare.com/rpi-zero-relay.htm)                                                                                   | beta testing                       |
| [HttpDevices](#http-devices)       | Teracom            | Teracom [TCW241](https://www.teracomsystems.com/ethernet/ethernet-io-module-tcw241/) industrial relay/sensor board                                                                                                                                 | production ready                   | 
| [HttpDevices](#http-devices)       | ShellyEm3          | Shelly [3EM](https://www.shelly.cloud/en-ch/products/product-overview/shelly-3-em) 3-phase energy power monitor                                                                                                                                    | production ready                   |
| [MqttDevices](#mqtt-devices)       | GoIotdeviceV3      | Another go-iotdevice instance connected to the same MQTT server                                                                                                                                                                                    | production ready                   |
| [GensetDevices](#genset-devices)   |                    | Generator set controller (start/stop sequence, I/O and output checks) built on top of other devices                                                                                                                                                | production ready                   |


See [Devices](#devices) section on how to configure each.

## Terminology

This project uses the following terminology:

* **Device** refers to a physical unit like a solar charger, or a relay board.
* A **Register** is a measurement or output that a device can have.
  E.g. "Battery Voltage" or "Relay 0". Each device can have multiple registers. For some devices the list
  of registers is simply defined by the type of device (e.g. Victron Energy MPPT 100 | 50) and for others it is configurable
  on the device (e.g. the TCW241).
  A Register has a technical name (alphanumeric, no spaces, used as the key in various JSON objects, e.g. "BatteryVoltage"),
  a description (shown in the frontend, e.g. "Battery Voltage"), a Unit (e.g. "V"), and a type (number, string, enum).
* A **value** is a reference to a register plus a number/string/enum-index depending on the type of register.
  E.g.: A value can be 13.80 and references the register "BatteryVoltage".
* A **view** is used in the HTTP server and the front-end.
  The front-end shows different subsets of devices/registers on different routes. A view defines such a subset.

## Deployment

There are three ways to deploy this tool:

- [Debian / Raspberry Pi OS](#debian--raspberry-pi-os-with-systemd): `.deb` package
- [Docker](#docker)
- [Manual build](#manual-build)

### Debian / Raspberry Pi OS with systemd

`.deb` packages for `amd64`, `arm64` and `armhf` are available. They require Debian 13 (trixie) with systemd.

The easiest way is to install the [koestler/apt](https://github.com/koestler/apt) repository
(follow the instructions in its README) and then install the package:

```bash
sudo apt install go-iotdevice
```

Alternatively, the `.deb` package can be downloaded directly from the
[GitHub Releases](https://github.com/koestler/go-iotdevice/releases) and installed:

```bash
# replace <version> and <arch> (amd64, arm64 or armhf)
curl -LO https://github.com/koestler/go-iotdevice/releases/download/v<version>/go-iotdevice_<version>_<arch>.deb
curl -LO https://github.com/koestler/go-iotdevice/releases/download/v<version>/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS
sudo apt install ./go-iotdevice_<version>_<arch>.deb
```

After the installation the service is enabled and running with a demo configuration (a simulated solar charger).
The web interface is available at <http://127.0.0.1:8000/>.
The service runs as the system user `go-iotdevice` which is a member of the group `dialout` (serial devices) and, when the group exists on the system, `gpio`.

Edit `/etc/go-iotdevice/config.yaml` (see `/usr/share/doc/go-iotdevice/full-config.yaml` for all options),
validate and apply it:

```bash
sudo -u go-iotdevice go-iotdevice --dry-run -c /etc/go-iotdevice/config.yaml
sudo systemctl restart go-iotdevice
```

Manage the service:

```bash
systemctl status go-iotdevice             # check service is running
journalctl -u go-iotdevice -f             # follow the log output
sudo systemctl disable --now go-iotdevice # turn it off
```

If [authentication](#authentication) is enabled, the user database must be readable by the service user:

```bash
sudo apt install apache2-utils
sudo htpasswd -c /etc/go-iotdevice/auth.passwd <user>
sudo chown root:go-iotdevice /etc/go-iotdevice/auth.passwd
sudo chmod 640 /etc/go-iotdevice/auth.passwd
```

### Docker

There are [GitHub actions](https://github.com/koestler/go-iotdevice/actions/workflows/docker-image.yml)
to automatically cross-compile amd64, arm64, and arm/v7
publicly available [docker images](https://github.com/koestler/go-iotdevice/pkgs/container/go-iotdevice).
The docker-container is built `FROM scratch` (it contains no shell or other tools), the binary is `/go-iotdevice` and the config is
expected to be at `/config.yaml`. The container runs as a non-root user `app`.

The GitHub tags use semantic versioning and whenever a tag like v2.3.4 is built, it is pushed to docker tags
v2, v2.3, and v2.3.4.

For auto-restart on system reboots, configuration, and networking I use `docker compose`. Here is an example file:
```yaml
# documentation/docker-compose.yml

services:
  go-iotdevice:
    restart: always
    image: ghcr.io/koestler/go-iotdevice:v3
    ports:
      - 127.0.0.1:8000:8000
    volumes:
      - ${PWD}/config.yaml:/config.yaml:ro
      #- ${PWD}/auth.passwd:/auth.passwd:ro
      - /dev:/dev
    privileged: true # used to access serial devices
    group_add: # add app user running the software to the dialout group
      - dialout

```

#### Setup
[Install Docker](https://docs.docker.com/engine/install/) first.

```bash
# create a directory for the docker compose project and config file
mkdir -p /srv/dc/go-iotdevice # or wherever you want to put docker-compose files
cd /srv/dc/go-iotdevice
curl https://raw.githubusercontent.com/koestler/go-iotdevice/main/documentation/docker-compose.yml -o docker-compose.yml
curl https://raw.githubusercontent.com/koestler/go-iotdevice/main/documentation/config.yaml -o config.yaml

# optional: download the full and commented configuration file for reference 
curl https://raw.githubusercontent.com/koestler/go-iotdevice/main/documentation/full-config.yaml -o full-config.yaml
# adapt config.yaml and configure devices

# start the container
docker compose up -d

# optional: check the log output to see how it's going
docker compose logs -f

# when config.yaml is changed, the container needs to be restarted
docker compose restart

# upgrade to the newest tag
docker compose pull
docker compose up -d
```

### Manual build

You can use `go install` to build the binary locally.
If you need the [frontend](https://github.com/koestler/js-iotdevice), you have to manually `npm run build` it and copy the files to the correct location.
Also, the swagger documentation will be missing. See [Local Development](#local-development) for more details.

```bash
go install github.com/koestler/go-iotdevice/v4@latest
curl https://raw.githubusercontent.com/koestler/go-iotdevice/main/documentation/config.yaml -o config.yaml

# optional: download the full and commented configuration file for reference 
curl https://raw.githubusercontent.com/koestler/go-iotdevice/main/documentation/full-config.yaml -o full-config.yaml
# adapt config.yaml and configure devices

# start the tool
go-iotdevice --config=config.yaml
```

### Configuration
The configuration is stored in a single yaml file. By default, it is read from `./config.yaml`.
This can be changed using the `--config=another-config.yaml` command line option.

There are mandatory fields and there are optional fields which have reasonable default values.

Environment variables are expanded in the whole file before it is parsed (`$VAR` and `${VAR}`).
A literal `$` in a value (e.g. in a password or the `JwtSecret`) is therefore replaced and there is no escape sequence.
Put such values into an environment variable instead and reference it (e.g. `Password: ${MQTT_PASSWORD}`).

See [Explained Full Configuration](#explained-full-configuration) for a complete list of all available configuration options.

## Devices
All devices have in common that this software extracts a relatively static set of registers
(list of available measurements/outputs) and extracts current values (readings) of those registers.

How the list of registers and the values are gathered depends on the type of device / connection.

### Victron devices
All Victron Energy solar chargers, some inverters and the BMV devices share the same VE.Direct protocol.
It is a binary protocol and requires the user to know the addresses of registers and how to decode enums.

The easiest way of connection is to use a [VE.Direct to USB interface](https://www.victronenergy.com/accessories/ve-direct-to-usb-interface).

This tool reads the deviceId, which is present in all devices, and then uses this id to determine if it is a
solar charger, an inverter or a battery monitor. A hardcoded list of known registers for this device is then used.

Configuration:

```yaml
VictronDevices:
  main-bmv: # used for reference in the view section
    Kind: Vedirect # tells the tool that we use the VE.Direct protocol
    Device: /dev/serial/by-id/usb-VictronEnergy_BV_VE_Direct_cable_VEXXXXX-if00-port0
    # Device: Could also be /dev/ttyUSB0, make sure the device is present / accessible
    # connect the interface and use ls -la /dev/serial/by-id/ to see what devices are available
    # Using a /dev/ttyUSB0 device directly can result in chaos after a reboot when multiple interfaces are connected 
    Filter:
      # The tool does not know if you have an auxiliary battery connected. You might want to skip some unused registers.
      SkipRegisters:
        - AuxVoltage
        - BatteryTemperature
        - MidPointVoltage
        - MidPointVoltageDeviation
        - AuxVoltageMinimum
        - AuxVoltageMaximum
```

### Modbus devices
[Modbus](https://en.wikipedia.org/wiki/Modbus) [RS485](https://en.wikipedia.org/wiki/RS-485) is an old industry bus
used in various devices like power meters. It has the advantage of connecting multiple devices via one serial device.
There are some relatively cheap relay boards
(e.g. [Waveshare Industrial Modbus RTU 8-ch Relay Module](https://www.waveshare.com/modbus-rtu-relay.htm))
available, which have a much lower power consumption when compared to ethernet-connected devices.

First, you need to configure the serial device connected to the bus.
Secondly, you need to configure each device on the bus individually.
Make sure that all devices on the bus have a unique address (use external tools like the Python scripts provided by some vendors).
Alternatively, you can add multiple Modbus serial services.

Configuration:

```yaml
Modbus:
  bus0:
    Device: /dev/ttyACM0 # the serial device
    BaudRate: 9600 # Choose a BaudRate supported by all connected devices. Often the BaudRate can be changed.

ModbusDevices:
  relay-board: # used for reference in the view section
    Bus: bus0 # the name of the bus as chosen above
    Kind: WaveshareRtuRelay8 # the type of board used
    Address: 0x01 # the address of the device on the Modbus
    Relays:
      # The tool does not know what you have connected to the relays. It simply gives them names like CH1, CH2, ...
      # use this section to add nice descriptions and labels for the open and closed state
      # This is shown in the HTTP frontend and also exposed via MQTT.
      CH1:
        Description: Main Inverter
        OpenLabel: Off
        ClosedLabel: On
      CH2:
        Description: Main To Aux Transfer
        OpenLabel: On
        ClosedLabel: Off
    Filter: # You can skip unused outputs
      SkipRegisters: [CH3, CH4, CH5, CH6, CH7, CH8]
```

### Gpio devices
GPIO devices use the GPIO pins of e.g. a Raspberry Pi to read and set individual pins.
The pins are controlled using the Linux GPIO character device via the [go-gpiocdev library](https://github.com/warthog618/go-gpiocdev).
Pins are referenced by their kernel line name, as listed by `gpioinfo`.

An example configuration for the [Waveshare Industrial 6-ch Relay Module for Raspberry Pi Zero](https://www.waveshare.com/rpi-zero-relay.htm):

```yaml
GpioDevices:
  gpio:
    LogDebug: True
    Inputs:
      TestInput:
        Pin: GPIO4 # just an example, the pin is not connected on the board
    Outputs:
      Relay1:
        Pin: GPIO5
        Description: Relay Channel 1
      Relay2:
        Pin: GPIO6
        Description: Relay Channel 2
      Relay3:
        Pin: GPIO13
        Description: Relay Channel 3
      Relay4:
        Pin: GPIO16
        Description: Relay Channel 4
      Relay5:
        Pin: GPIO19
        Description: Relay Channel 5
      Relay6:
        Pin: GPIO20
        Description: Relay Channel 6
```

### Http devices
HTTP devices do not have a direct serial connection to go-iotdevice.
Instead, they must be reachable via a network connection which makes them very versatile.

Configuration:

```yaml
HttpDevices:
  control0:
    Url: http://control0/ # how to reach the device; can also be http://192.168.0.42/
    Kind: Teracom
    Username: admin # optionally, if you have a login configured, add the cleartext user/password here
    Password: letMeIn
    Filter:
      # Some devices have quite an extensive list of registers
      SkipCategories:
        # use this list to skip certain unused sections
        - Analog Inputs
        - Virtual Inputs
        - Digital Inputs
        - Alarms
      # or skip certain registers
      SkipRegisters: [R2, R3, R4]
```

### MQTT devices
MQTT devices receive values from an MQTT broker. E.g. if you have multiple computers running go-iotdevice,
and you want to have all the devices in the same front-end.

For this to work, you need to define an MqttDevice and then configure an MqttClient to connect to a broker and send data
to this MQTT device.

For the `GoIotdeviceV3` kind, you need to give it the Topic of the structure (see [Mqtt Interface Structure](#structure))
message. This structure is then used to generate the list of registers and subscribe to the
[Realtime](#realtime) and [Telemetry](#telemetry) messages. Both work at the same time.
Additionally, if the [Command](#command) topic is available, it is used to control outputs.

```yaml
MqttClients:
  local:
    Broker: tcp://127.0.0.1:1883
    User: user
    Password: 424242

    MqttDevices:
      main-bmv:
        MqttTopics:
          - go-iotdevice/struct/main-bmv

MqttDevices:
  main-bmv:
    Kind: GoIotdeviceV3
```

### Genset devices
A genset device is a controller for a generator set. It does not talk to hardware directly. Instead, its inputs
(switches, temperatures, output measurements) are bound to registers of other devices and its outputs
(ignition, starter, fan, pump, load) are bound to writable registers of other devices using `InputBindings` and `OutputBindings`.
See [internal/gensetDevice/README.md](internal/gensetDevice/README.md) for a description of the states, inputs, outputs
and configuration variables and the [Explained Full Configuration](#explained-full-configuration) for an example.

## Http Interface
There is a stable REST-API to fetch the views, devices, registers, and values.
Additionally, patch requests are implemented to set a controllable register (e.g. an output of a relay board).
Patch requests always require a logged-in user (see [Authentication](#authentication)), even for public views.
Without an `Authentication` section, registers cannot be written via HTTP.
This API is used by the built-in front-end and can also be used for custom integrations.
See /api/v2/docs/swagger.html and /api/v2/docs/swagger.json (also available as /api/v2/docs/swagger.yaml) for built-in swagger documentation.

## Authentication
The tool can use [JWT](https://jwt.io/) to make certain views only available after a login. The user database
is stored in an htpasswd file which can be changed without restarting the server.
Already issued tokens stay valid until they expire (`JwtValidityPeriod`), also when the user is changed or removed in the file.

### Configuration

There are two relevant sections in the configuration file:

1. Adding the `Authentication:` section enables the login/authentication mechanism.
The `JwtSecret` is used to sign the tokens. When left unconfigured, a new random secret is generated on each
startup of the backend. This results in all users being logged out after each restart of the server.
It's therefore best to hardcode a random secret. When set, it must be at least 32 characters long.

2. Per `View`, you can define a list of `AllowedUsers`. When the list is present and has at least one entry, only
usernames on that list can access this view. If the list is empty, the view is public and can be accessed anonymously, without logging in.
Anonymous users can only read; writing a register (PATCH) always requires a logged-in user.

### User database
The only supported authentication backend at the moment is a simple htpasswd file. Set it up as follows:

```bash
htpasswd -c auth.passwd lorenz
# enter password twice
htpasswd auth.passwd daniela
# enter another password twice
```

### Nginx reverse proxy
I normally run this service behind an [Nginx](https://nginx.org/en/) server configured as a reverse proxy. It can take care of:
 * Serving multiple different applications on the same address using [SNI](https://en.wikipedia.org/wiki/Server_Name_Indication).
 * Caching on a fast cloud server in front of a device connected via a slow mobile connection.
 * https termination

#### Setup
It's assumed that you understand each of the following steps in detail. It's just to make the setup steps as quick as possible. 

```bash
# install nginx / curl / certbot
apt update && apt install -y nginx curl certbot

# define on what URL the tool shall be reachable
SITE=foo.example.com
CONFFILE=$SITE".conf"

# create a temporary nginx configuration that only serves the Let's Encrypt challenge
# (the final configuration references certificates that do not exist yet)
mkdir -p /srv/www-acme-challenge/$SITE
cat > /etc/nginx/sites-available/$CONFFILE <<EOF
server {
    listen 80;
    listen [::]:80;
    server_name $SITE;
    location /.well-known/acme-challenge {
        root /srv/www-acme-challenge/$SITE/;
    }
}
EOF
cd /etc/nginx/sites-enabled
ln -s "../sites-available/"$CONFFILE
service nginx reload

# request the certificate
certbot certonly --authenticator webroot --webroot-path /srv/www-acme-challenge/$SITE -d $SITE

# replace the temporary configuration with the real one
cd /etc/nginx/sites-available/
curl https://raw.githubusercontent.com/koestler/go-iotdevice/main/documentation/nginx-example.conf -o $CONFFILE
sed -i "s/example.com/$SITE/g" $CONFFILE

# edit the proxy_pass directive to the correct address for the service
emacs $CONFFILE 

# reload the nginx config
service nginx reload 
```

## MQTT Interface
This tool can connect to one or multiple MQTT servers and publish messages regarding the availability
(whether a device is online), available registers, and current values.
There are 5 different kinds of outgoing messages
(**Availability**, **Structure**, **Telemetry**, **Realtime**, **HomeassistantDiscovery**)
and one kind of incoming message (**Command**).

For each kind of outgoing message, you can configure the MQTT retain flag (server stores messages)
and what devices/registers shall be transmitted. Incoming command messages have no retain flag.

### Availability of go-iotdevice
go-iotdevice sends the message `online` whenever it connects to an MQTT broker and sends `offline` when it properly shuts down.
Additionally, the `offline` message is registered as the last will message and the broker will distribute it automatically
when the connection breaks.

The topic contains the `ClientId` of the MQTT client. By default, it is `go-iotdevice-<random UUID>` and changes on each start.
The examples in this document assume `ClientId: go-iotdevice` is configured.

Examples:
```
go-iotdevice/avail/go-iotdevice online
go-iotdevice/avail/go-iotdevice offline
```

### Availability of a device
Whenever a device becomes connected/disconnected (serial connection established/lost) an `online`/`offline`
message per device can be sent. However, MQTT only allows for one last will message. Therefore, to reliably check if
a device is available, both the availability message of the client and the device must be checked.

Examples:
```
go-iotdevice/avail/my-device online
go-iotdevice/avail/my-device offline
```

### Structure
For other instances of go-iotdevice or also for third-party software to know when devices are available and
what registers they have, a message containing the current structure of the device is published. It contains a list
of registers as well as the topics for the availability, telemetry, real-time, and command message such that the receiver
knows where to subscribe to get current values/control the outputs.

Structure messages are sent whenever a register is added or changed by default (Interval=0s, on-update mode) with the retain
flag set (the broker stores those messages for new clients). Changes within 100 ms are combined into one message.
A structure message always contains the full list of registers (and not only the added or changed ones).
Alternatively, the full structure can also be sent repeatedly (Interval>0, the first message is sent after one interval).

Example:
```
go-iotdevice/struct/my-device {
  "Avail":["go-iotdevice/avail/go-iotdevice","go-iotdevice/avail/my-device"],
  "Tele":"go-iotdevice/tele/my-device",
  "Real":"go-iotdevice/real/my-device/%RegisterName%",
  "Cmnd":"go-iotdevice/cmnd/my-device/%RegisterName%",
  "Regs":[
    {"Cat":"Analog Inputs","Name":"AI1","Desc":"inputA","Type":"number","Unit":"V","Sort":100,"Cmnd":false},
    {"Cat":"Digital Inputs","Name":"DI1","Desc":"Digital Input 1","Type":"enum","Enum":{"0":"OPEN","1":"CLOSED"},"Sort":300,"Cmnd":false},
    {"Cat":"Relays","Name":"R1","Desc":"Relay 1","Type":"enum","Enum":{"0":"OFF","1":"ON","2":"in pulse"},"Sort":400,"Cmnd":true},
    {"Cat":"Alarms","Name":"AI2Alarm","Desc":"Analog Input 2","Type":"enum","Enum":{"0":"OK","1":"ALARMED"},"Sort":501,"Cmnd":false},
    {"Cat":"General","Name":"Time","Desc":"Time","Type":"string","Sort":602,"Cmnd":false},
    {"Cat":"Device Info","Name":"DeviceName","Desc":"Device Name","Type":"string","Sort":700,"Cmnd":false}
  ]
}
```

Since MQTT payloads are sent uncompressed, size matters and fields are abbreviated:
Avail=AvailabilityTopics, Tele=TelemetryTopic, Real=RealtimeTopic, Cmnd=CommandTopic/Writable, Regs=Registers, Cat=Category, Desc=Description

### Telemetry
There are two ways to receive values. Telemetry messages are sent periodically (1s by default) per device and contain
all the current values. No telemetry message is sent while a device is unavailable.

Example:
```
go-iotdevice/tele/teracom {
  "Time":"2023-11-15T16:55:42+01:00",
  "NextTelemetry":"2023-11-15T16:55:52+01:00",
  "Model":"Teracom",
  "NumericValues":{
    "AI1":{"Cat":"Analog Inputs","Desc":"inputA","Val":0.02,"Unit":"V"}
  },
  "TextValues":{
    "DeviceName":{"Cat":"Device Info","Desc":"Device Name","Val":"TCW241"},
    "Time":{"Cat":"General","Desc":"Time","Val":"18:58:19"}
  },
  "EnumValues":{
    "AI2Alarm":{"Cat":"Alarms","Desc":"Analog Input 2","Idx":1,"Val":"ALARMED"},
    "DI1":{"Cat":"Digital Inputs","Desc":"Digital Input 1","Idx":0,"Val":"OPEN"},
    "R1":{"Cat":"Relays","Desc":"Relay 1","Idx":1,"Val":"ON"}
  }
}
```

For easy parsing, values are separated by type. To make telemetry usable without the structure message, it also
includes Cat=Category, Desc=Description, and Unit fields.

### Realtime
Real-time messages are sent per device and register only when a value changes. They can either be sent
immediately (Interval=0) or batched (Interval>0). With Interval>0, changed numeric values are collected and only the newest value per register is sent once per interval;
enum and text values are still sent immediately. This is useful for some devices that change some values very often.

Examples:
```
go-iotdevice/real/my-device/AI1 {"NumVal":0.02}
go-iotdevice/real/my-device/DI1 {"EnumIdx":0}
go-iotdevice/real/my-device/Time {"TextVal":"19:00:24"}
```

Real-time messages are small and only contain the value. The unit and nice names must be retrieved separately (e.g. via the structure messages).

### Command
This tool can subscribe to command topics to receive commands to set an output to a specific state (e.g. switch a relay).
The topic encodes the device and the register name of the output that shall be changed. The payload has the same format
as real-time messages and encodes the desired value.

Examples:
```
go-iotdevice/cmnd/my-device/R1 {"EnumIdx": 0}
go-iotdevice/cmnd/my-device/R1 {"EnumIdx": 1}
```

Example of how to switch Relay 1 of a device called dev0 into the on position via mosquitto:

```bash
mosquitto_pub -h 172.19.0.4 -t go-iotdevice/cmnd/dev0/R1 -m "{\"EnumIdx\": 1}"
```

### HomeassistantDiscovery
These messages are such that Home Assistant automatically shows read-only registers as sensors and writable registers
as switches. See [Home Assistant MQTT](https://www.home-assistant.io/integrations/mqtt/#mqtt-discovery).

Discovery messages for sensors are only sent for devices/registers for which real-time messages are active because
they are used to transmit the actual values. Without `Realtime` enabled for a device (and passing its filter), no discovery message
is sent at all. Switches are only advertised for writable enum registers with at least two entries for which the command topic is active. 
Use filters in the Realtime and Command configuration section to restrict what devices/registers are shown in Home Assistant.
Also, consider setting `Realtime->Interval=500ms`. Home Assistant can easily be overloaded by hundreds of registers.

Examples:
```
homeassistant/sensor/go-iotdevice/my-device-ai1/config {
  "uniq_id":"my-device-ai1",
  "name":"my-device inputA",
  "avty":[{"t":"go-iotdevice/avail/go-iotdevice"},{"t":"go-iotdevice/avail/my-device"}],
  "avty_mode":"all",
  "stat_t":"go-iotdevice/real/my-device/AI1",
  "val_tpl":"{{ value_json.NumVal }}",
  "unit_of_meas":"V"
}
homeassistant/switch/go-iotdevice/my-device-r1/config {
  "uniq_id":"my-device-r1",
  "name":"my-device Relay 1",
  "avty":[{"t":"go-iotdevice/avail/go-iotdevice"},{"t":"go-iotdevice/avail/my-device"}],
  "avty_mode":"all",
  "cmd_t":"go-iotdevice/cmnd/my-device/R1",
  "stat_t":"go-iotdevice/real/my-device/R1",
  "val_tpl":"{{ value_json.EnumIdx }}",
  "pl_off":"{\"EnumIdx\":0}",
  "pl_on":"{\"EnumIdx\":1}",
  "stat_off":"0",
  "stat_on":"1"
}
```

## Development

### Local development
For development, this backend can be compiled and run locally.
In addition, it's then best to also run the [front-end](https://github.com/koestler/js-iotdevice) locally. 

This tool can proxy requests to a local server serving the front-end. Use e.g.:

```yaml
HttpServer:                                                # optional, when missing: http server is not started
  Bind: "[::1]"                                            # mandatory, use [::] to bind all interfaces (both IPv4 and IPv6), [::1] for the IPv6 loopback only and 0.0.0.0 to only enable IPv4
  Port: 8000                                               # optional, default 8000
  FrontendProxy: "http://127.0.0.1:3000/"
 ```  
 
Alternatively, put a frontend build into the directory configured by `FrontendPath` (default `./frontend-build/`).

Build and run: 
  
```bash
go build && ./go-iotdevice
```

### Compile and run inside docker
Alternatively, if you don't have Golang installed locally, you can compile and run it inside Docker:

```bash
# versions are pinned in the env: section of .github/workflows/docker-image.yml
docker build -f docker/Dockerfile -t go-iotdevice \
  --build-arg GO_VERSION=1.27.3 --build-arg SWAG_VERSION=v1.16.6 --build-arg FRONTEND_VERSION=v2.4.1 .
docker run --rm --name go-iotdevice -p 127.0.0.1:8000:8000 \
  -v "$(pwd)"/documentation/config.yaml:/config.yaml:ro \
  go-iotdevice
```

### Build the Debian package locally
```bash
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
# the script also needs Node.js (npx) and curl
# versions are pinned in the env: section of .github/workflows/deb-package.yml
SWAG_VERSION=v1.16.6 FRONTEND_VERSION=v2.4.1 \
deb/build-deb.sh amd64   # or arm64 / armhf; result is in dist/
```

### Generate swagger documentation
```bash
go install github.com/swaggo/swag/cmd/swag@latest
go generate docs.go
```
The last step of `go generate` builds the HTML documentation using `npx @redocly/cli`, so Node.js must be installed as well.

### Run tests
```bash
go test ./...
```

### Update README.md
```bash
npx embedme README.md
```

## Explained Full Configuration
```yaml
# documentation/full-config.yaml

Version: 2                                                 # mandatory, configuration file format; must be set to 2 for >=v3 of this tool. Older formats are not supported anymore.
ProjectTitle: Configurable Title of Project                # optional, default go-iotdevice, title is shown in the http frontend
LogConfig: true                                            # optional, default true, outputs the full configuration structure including used defaults on startup
LogWorkerStart: true                                       # optional, default true, outputs what devices and mqtt clients are started
LogStateStorageDebug: false                                # optional, default false, logs all changed values that are forwarded to the internal state value storage
LogCommandStorageDebug: false                              # optional, default false, logs all changed values that are forwarded to the internal command value storage

HttpServer:                                                # optional, when missing: http server is not started
  Bind: "[::]"                                             # mandatory, use [::1] to only enable the loopback and [::] to bind all interfaces (both IPv4 and IPv6)
  Port: 8000                                               # optional, default 8000, what tcp port to listen on, low-ports like 80 only work when started as root
  LogRequests: true                                        # optional, default true, enable the http access log to stderr
  # configure either FrontendProxy or FrontendPath; this is not enforced, when both are set FrontendProxy wins
  #FrontendProxy: "http://127.0.0.1:3000/"                 # optional, default deactivated; proxies the frontend to another server; useful for development
  FrontendPath: ./frontend-build/                          # optional, default "./frontend-build/", path to a static frontend build
  DocsPath: ./docs/                                        # optional, default "./docs/", path to the swagger documentation files (swagger.html, swagger.json, swagger.yaml)
  FrontendExpires: 5m                                      # optional, default 5min, what cache-control header to send for static files
  ConfigExpires: 1m                                        # optional, default 1min, what cache-control header to send for configuration endpoints
  LogDebug: false                                          # optional, default false, output debug messages related to the http server

Authentication:                                            # optional, when missing: login is disabled
  #JwtSecret: 'change-me'  # optional, default new random string on startup, used to sign the JWT tokens; when set, it must be at least 32 characters long
                                                           # use a fixed, secure, random value (e.g. `pwgen -s 64 1`) to allow users to stay logged in on restart
  JwtValidityPeriod: 1h                                    # optional, default 1h, users are logged out after this time
  HtaccessFile: ./auth.passwd                              # mandatory, where the file generated by htpasswd can be found

MqttClients:                                               # optional, when empty, no mqtt connection is made
  local:                                                   # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Broker: tcp://mqtt.example.com:1883                    # mandatory, the URL to the server, use tcp:// or ssl://
    ProtocolVersion: 5                                     # optional, default 5, must be 5 always, only mqtt protocol version 5 is supported

    User: dev                                              # optional, default empty, the username used for authentication
    Password: zee4AhRi                                     # optional, default empty, the plain text password used for authentication
    #ClientId: go-iotdevice                                # optional, default go-iotdevice-UUID (-> random on each startup), mqtt client id, make sure it is unique per mqtt-server

    KeepAlive: 1m                                          # optional, default 60s, how often a ping is sent to keep the connection alive
    ConnectRetryDelay: 10s                                 # optional, default 10s, when disconnected: delay before a connection attempt is made
    ConnectTimeout: 5s                                     # optional, default 5s, timeout for establishing the connection (including the MQTT CONNECT/CONNACK handshake), increase on slow networks
    TopicPrefix: go-iotdevice/                             # optional, default go-iotdevice/, %Prefix% is replaced with this string
    ReadOnly: false                                        # optional, default false, when true, no messages are sent to the server (overrides all section Enabled flags except Command)
    MaxBacklogSize: 4096                                   # optional, default 4096, min 8, max number of mqtt messages to store when connection is offline

    MqttDevices:                                           # optional, default empty, which mqtt devices shall receive messages from this client
      bmv1:                                                # mandatory, the identifier of the MqttDevice
        MqttTopics:                                        # mandatory, at least 1 topic must be defined
          - go-iotdevice/struct/bmv1                       # what topic to subscribe to; must match StructureTopic of the sending device

    AvailabilityClient:
      Enabled: true                                        # optional, default true, whether to send online messages and register an offline message as will
      TopicTemplate: '%Prefix%avail/%ClientId%'            # optional, default as shown, what topic to use for online/offline messages of the go-iotdevice instance
      Retain: true                                         # optional, default true, the mqtt retain flag for availability messages
      Qos: 1                                               # optional, default 1, what quality-of-service level shall be used for publishing (subscriptions always use QoS 1)

    AvailabilityDevice:
      Enabled: true                                        # optional, default true, whether to send online/offline messages (no will message is registered)
      TopicTemplate: '%Prefix%avail/%DeviceName%'          # optional, default as shown, what topic to use for online/offline messages of a specific device
      Retain: true                                         # optional, default true, the mqtt retain flag for availability messages
      Qos: 1                                               # optional, default 1, what quality-of-service level shall be used for publishing (subscriptions always use QoS 1)
      Devices:                                             # optional, default all, a list of devices to match
        bmv0:                                              # use device identifiers of the VictronDevices, ModbusDevices etc. sections

    Structure:
      Enabled: true                                        # optional, default false, whether to send messages containing the list of registers/types
      TopicTemplate: '%Prefix%struct/%DeviceName%'         # optional, default as shown, what topic to use for structure messages
      Interval: 0s                                         # optional, default 0, 0 means on-update mode: sent whenever a register is added or changed, otherwise the full structure is repeated after each interval (the first repetition is sent one interval after startup) (useful when retain is false)
      Retain: true                                         # optional, default true, the mqtt retain flag for structure messages
      Qos: 1                                               # optional, default 1, what quality-of-service level shall be used for publishing (subscriptions always use QoS 1)
      Devices:                                             # optional, default all, a list of devices to match
        bmv0:                                              # use device identifiers of the VictronDevices, ModbusDevices etc. sections
          Filter:                                          # optional, default include all, defines which registers are included,
                                                           # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
            IncludeRegisters:                              # optional, default empty, if a register is on this list, it is returned
            SkipRegisters:                                 # optional, default empty, if a register is on this list, it is not returned
            IncludeCategories:                             # optional, default empty, all registers of the given category that are not explicitly skipped are returned
            SkipCategories:                                # optional, default empty, all registers of the given category that are not explicitly included are not returned
            DefaultInclude: True                           # optional, default true, whether to return the registers that do not match any include/skip rule


    Telemetry:
      Enabled: true                                        # optional, default false, whether to send telemetry messages (one per device)
      TopicTemplate: '%Prefix%tele/%DeviceName%'           # optional, default as shown, what topic to use for telemetry messages
      Interval: 1s                                         # optional, default 1s, how often to send telemetry mqtt messages
      Retain: false                                        # optional, default false, the mqtt retain flag for telemetry messages
      Qos: 1                                               # optional, default 1, what quality-of-service level shall be used for publishing (subscriptions always use QoS 1)
      Devices:                                             # optional, default all, a list of devices to match
        bmv0:                                              # use device identifiers of the VictronDevices, ModbusDevices, etc. sections
          Filter:                                          # optional, default include all, defines which registers are included,
            # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
            IncludeRegisters:                              # optional, default empty, if a register is on this list, it is returned
            SkipRegisters:                                 # optional, default empty, if a register is on this list, it is not returned
            IncludeCategories:                             # optional, default empty, all registers of the given category that are not explicitly skipped are returned
            SkipCategories:                                # optional, default empty, all registers of the given category that are not explicitly included are not returned
            DefaultInclude: True                           # optional, default true, whether to return the registers that do not match any include/skip rule

    Realtime:
      Enabled: true                                        # optional, default false, whether to enable sending real-time messages
      TopicTemplate: '%Prefix%real/%DeviceName%/%RegisterName%' # optional, default as shown, what topic to use for real-time messages
      Interval: 0s                                         # optional, default 0; 0 means send immediately when a value changes, otherwise changed numeric values are batched and sent once per interval (enum and text values are still sent immediately)
      Retain: false                                        # optional, default false, the mqtt retain flag for real-time messages
      Qos: 1                                               # optional, default 1, what quality-of-service level shall be used for publishing (subscriptions always use QoS 1)
      Devices:                                             # optional, default all, a list of devices to match
        bmv0:                                              # messages are only sent for this device
          Filter:                                          # optional, default include all, defines which registers are included,
                                                           # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
            IncludeRegisters:                              # optional, default empty, if a register is on this list, it is returned
              - BatteryVoltage                             # the BatteryVoltage register is sent no matter if its category is listed under categories
              - Power
            SkipRegisters:                                 # optional, default empty, if a register is on this list, it is not returned
            IncludeCategories:                             # optional, default empty, all registers of the given category that are not explicitly skipped are returned
              - Essential                                  # all registers of the category essential are sent, unless they are listed under SkipRegisters
            SkipCategories:                                # optional, default empty, all registers of the given category that are not explicitly included are not returned
            DefaultInclude: False                          # optional, default true, whether to return the registers that do not match any include/skip rule

    HomeassistantDiscovery:
      Enabled: true                                        # optional, default false, whether to enable sending homeassistant auto-discovery messages
      TopicTemplate: 'homeassistant/%Component%/%NodeId%/%ObjectId%/config' # optional, default as shown, topic to use for homeassistant discovery messages
      Interval: 0s                                         # optional, default 0, 0 means on-update mode: sent whenever a register is added or changed, otherwise the discovery messages are repeated after each interval (the first repetition is sent one interval after startup) (useful when retain is false)
      Retain: false                                        # optional, default false, the mqtt retain flag for homeassistant discovery messages
      Qos: 1                                               # optional, default 1, what quality-of-service level shall be used for publishing (subscriptions always use QoS 1)
      Devices:                                             # optional, default all, a list of devices to match
        bmv0:                                              # use device identifiers of the VictronDevices, ModbusDevices, etc. sections
          Filter:                                          # optional, default include all, defines which registers are included,
            # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
            IncludeRegisters:                              # optional, default empty, if a register is on this list, it is returned
            SkipRegisters:                                 # optional, default empty, if a register is on this list, it is not returned
            IncludeCategories:                             # optional, default empty, all registers of the given category that are not explicitly skipped are returned
            SkipCategories:                                # optional, default empty, all registers of the given category that are not explicitly included are not returned
            DefaultInclude: True                           # optional, default true, whether to return the registers that do not match any include/skip rule

    Command:
      Enabled: true                                        # optional, default false, whether to receive and execute command messages
      TopicTemplate: '%Prefix%cmnd/%DeviceName%/%RegisterName%' # optional, default as shown, what topic to use for command messages
      Qos: 1                                               # optional, default 1, currently unused: command topics are always subscribed with QoS 1
      Devices:                                             # optional, default all, a list of devices to match
        bmv0:                                              # commands are only received for this device
          Filter:                                          # optional, default include all, defines which registers are included,
            # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
            IncludeRegisters:                              # optional, default empty, if a register is on this list, it is returned
              - BatteryVoltage                             # the BatteryVoltage register can be controlled no matter if its category is listed under categories
              - Power
            SkipRegisters:                                 # optional, default empty, if a register is on this list, it is not returned
            IncludeCategories:                             # optional, default empty, all registers of the given category that are not explicitly skipped are returned
              - Essential                                  # all registers of the category essential can be controlled, unless they are listed under SkipRegisters
            SkipCategories:                                # optional, default empty, all registers of the given category that are not explicitly included are not returned
            DefaultInclude: False                          # optional, default true, whether to return the registers that do not match any include/skip rule

    LogDebug: false                                        # optional, default false, very verbose debug log of the mqtt connection
    LogMessages: false                                     # optional, default false, log all incoming mqtt messages (payloads are truncated to 80 bytes)

Modbus:                                                    # optional, when empty, no modbus handler is started
  bus0:                                                    # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Device: /dev/ttyACM0                                   # mandatory, the RS485 serial device
    BaudRate: 4800                                         # mandatory, eg. 9600
    ReadTimeout: 100ms                                     # optional, default 100ms, timeout of a single serial read; the serial driver rounds it to steps of 100ms (minimum 100ms, maximum 25.5s)
    LogDebug: false                                        # optional, default false, verbose debug log

VictronDevices:                                            # optional, a list of Victron Energy devices to connect to
  bmv0:                                                    # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Device: /dev/serial/by-id/usb-VictronEnergy_BV_VE_Direct_cable_VEHTVQT-if00-port0 # mandatory except if Kind: Random*, the path to the usb-to-serial converter
    Kind: Vedirect                                         # mandatory, possibilities: Vedirect, RandomBmv, RandomSolar, always set to Vedirect except for development
    PollInterval: 500ms                                    # optional, default 0.5s, how often to fetch the registers
    IoLog:                                                 # optional, default empty, path to a file where the raw io is logged
    Filter:                                                # optional, default include all, defines which registers are included,
                                                           # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
      IncludeRegisters:                                    # optional, default empty, if a register is on this list, it is returned
      SkipRegisters:                                       # optional, default empty, if a register is on this list, it is not returned
        - BatteryTemperature                               # for BMV devices without a temperature sensor connected
        - AuxVoltage                                       # for BMV devices without a mid- or starter-voltage reading
      IncludeCategories:                                   # optional, default empty, all registers of the given category that are not explicitly skipped are returned
      SkipCategories:                                      # optional, default empty, all registers of the given category that are not explicitly included are not returned
        - Settings                                         # for solar devices it might make sense to not fetch/output the settings
      DefaultInclude: True                                 # optional, default true, whether to return the registers that do not match any include/skip rule
    RestartInterval: 200ms                                 # optional, default 200ms, how fast to restart the device if it fails / disconnects
    RestartIntervalMaxBackoff: 1m                          # optional, default 1m, when it fails, the restart interval is exponentially increased up to this maximum
    LogDebug: false                                        # optional, default false, enable debug log output
    LogComDebug: false                                     # optional, default false, enable a verbose log of the communication with the device

ModbusDevices:                                             # optional, a list of devices connected via ModBus
  modbus-rtu0:                                             # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Bus: bus0                                              # mandatory, the identifier of the modbus to use
    Kind: WaveshareRtuRelay8                               # mandatory, type/model of the device; possibilities: WaveshareRtuRelay8, Finder7M38
    Address: 0x01                                          # mandatory, the modbus address of the device, either decimal (e.g. 10) or hex string (e.g. 0x0A)
    Relays:                                                # optional, default empty, a map of custom labels for the relays
      CH1:
        Description: Lamp                                  # optional, default name, a nice title displayed in the frontend
        OpenLabel: Off                                     # optional, default "open", a label for the open state
        ClosedLabel: On                                    # optional, default "closed", a label for the closed state
    PollInterval: 1s                                       # optional, default 1s, how often to fetch the device status

    Filter:                                                # optional, default include all, defines which registers are included,
      # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
      IncludeRegisters:                                    # optional, default empty, if a register is on this list, it is returned
      SkipRegisters:                                       # optional, default empty, if a register is on this list, it is not returned
      IncludeCategories:                                   # optional, default empty, all registers of the given category that are not explicitly skipped are returned
      SkipCategories:                                      # optional, default empty, all registers of the given category that are not explicitly included are not returned
      DefaultInclude: True                                 # optional, default true, whether to return the registers that do not match any include/skip rule
    RestartInterval: 200ms                                 # optional, default 200ms, how fast to restart the device if it fails / disconnects
    RestartIntervalMaxBackoff: 1m                          # optional, default 1m, when it fails, the restart interval is exponentially increased up to this maximum
    LogDebug: false                                        # optional, default false, enable debug log output
    LogComDebug: false                                     # optional, default false, currently has no effect for this kind of device

  modbus-finder:                                           # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Bus: bus0                                              # mandatory, the identifier of the modbus to use
    Kind: Finder7M38                                       # mandatory, type/model of the device; possibilities: WaveshareRtuRelay8, Finder7M38
    Address: 33                                            # mandatory, the modbus address of the device, either decimal (e.g. 33) or hex string (e.g. 0x0A)

GpioDevices:                                               # optional, a list of devices controlled via gpio
  gpio0:                                                   # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Filter:                                                # optional, default include all, defines which registers are included,
      # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
      IncludeRegisters:                                    # optional, default empty, if a register is on this list, it is returned
      SkipRegisters:                                       # optional, default empty, if a register is on this list, it is not returned
      IncludeCategories:                                   # optional, default empty, all registers of the given category that are not explicitly skipped are returned
      SkipCategories:                                      # optional, default empty, all registers of the given category that are not explicitly included are not returned
      DefaultInclude: True                                 # optional, default true, whether to return the registers that do not match any include/skip rule
    RestartInterval: 200ms                                 # optional, default 200ms, how fast to restart the device if it fails / disconnects
    RestartIntervalMaxBackoff: 1m                          # optional, default 1m, when it fails, the restart interval is exponentially increased up to this maximum
    LogDebug: false                                        # optional, default false, enable debug log output
    LogComDebug: false                                     # optional, default false, currently has no effect for this kind of device
    Chip: gpiochip0                                        # optional, default gpiochip0, the gpiochip to use. See output of gpioinfo
    InputDebounce: 100ms                                   # optional, default 100ms, debounce the input signal, 0 to disable
    InputOptions: []                                       # optional, default unchanged, at most one entry, valid options: WithBiasDisabled, WithPullDown, WithPullUp
    OutputOptions: []                                      # optional, default unchanged, at most one entry, valid options: AsOpenDrain, AsOpenSource, AsPushPull
    Inputs:                                                # optional, a list of inputs
      Switch0:                                             # mandatory, a technical name used for the register
        Pin: GPIO2                                         # mandatory, the kernel line name of the gpio as shown by `gpioinfo`, e.g. "GPIO2".
        Description: Switch 0                              # optional, default name, a nice title displayed in the frontend
        LowLabel: Pressed                                  # optional, default "low", a label for the low state
        HighLabel: Released                                # optional, default "high", a label for the high state
      Switch1:                                             # mandatory, a technical name used for the register
        Pin: GPIO3                                         # mandatory, the kernel line name of the gpio as shown by `gpioinfo`, e.g. "GPIO2".
        Description: Switch 1                              # optional, default name, a nice title displayed in the frontend
    Outputs:                                               # optional, a list of outputs
      Relay0:                                              # mandatory, a technical name used for the register
        Pin: GPIO4                                         # mandatory, the kernel line name of the gpio as shown by `gpioinfo`, e.g. "GPIO2".
        Description: Relay 0                               # optional, default name, a nice title displayed in the frontend
        LowLabel: Off                                      # optional, default "low", a label for the low state
        HighLabel: On                                      # optional, default "high", a label for the high state
      Relay1:                                              # mandatory, a technical name used for the register
        Pin: GPIO5                                         # mandatory, the kernel line name of the gpio as shown by `gpioinfo`, e.g. "GPIO2".
        Description: Relay 1                               # optional, default name, a nice title displayed in the frontend

HttpDevices:                                               # optional, a list of devices controlled via http
  tcw241:                                                  # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Url: http://control0/                                  # mandatory, URL to the device; supported protocol is http/https; e.g. http://device0.local/
    Kind: Teracom                                          # mandatory, type/model of the device; possibilities: Teracom, ShellyEm3
    Username: admin                                        # optional, default empty, username used to log in
    Password: my-secret                                    # optional, default empty, password used to log in
    PollInterval: 1s                                       # optional, default 1s, how often to fetch the device status
    MaxRetries: 3                                          # optional, default 3, min 0, how often a failed poll request is retried before the device is restarted; commands are only retried when the connection could not be established
    Filter:                                                # optional, default include all, defines which registers are included,
      # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
      IncludeRegisters:                                    # optional, default empty, if a register is on this list, it is returned
      SkipRegisters:                                       # optional, default empty, if a register is on this list, it is not returned
      IncludeCategories:                                   # optional, default empty, all registers of the given category that are not explicitly skipped are returned
      SkipCategories:                                      # optional, default empty, all registers of the given category that are not explicitly included are not returned
      DefaultInclude: True                                 # optional, default true, whether to return the registers that do not match any include/skip rule
    RestartInterval: 200ms                                 # optional, default 200ms, how fast to restart the device if it fails / disconnects
    RestartIntervalMaxBackoff: 1m                          # optional, default 1m, when it fails, the restart interval is exponentially increased up to this maximum
    LogDebug: false                                        # optional, default false, enable debug log output
    LogComDebug: false                                     # optional, default false, currently has no effect for this kind of device

MqttDevices:                                               # optional, a list of devices receiving their values via an MQTT server from another instance
  bmv1:                                                    # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Kind: GoIotdeviceV3                                    # mandatory, only GoIotdeviceV3 is supported at the moment
    Filter:                                                # optional, default include all, defines which registers are included,
      # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
      IncludeRegisters:                                    # optional, default empty, if a register is on this list, it is returned
      SkipRegisters:                                       # optional, default empty, if a register is on this list, it is not returned
      IncludeCategories:                                   # optional, default empty, all registers of the given category that are not explicitly skipped are returned
      SkipCategories:                                      # optional, default empty, all registers of the given category that are not explicitly included are not returned
      DefaultInclude: True                                 # optional, default true, whether to return the registers that do not match any include/skip rule
    RestartInterval: 200ms                                 # optional, default 200ms, currently has no effect, an MqttDevice never fails
    RestartIntervalMaxBackoff: 1m                          # optional, default 1m, currently has no effect, an MqttDevice never fails
    LogDebug: false                                        # optional, default false, enable debug log output
    LogComDebug: false                                     # optional, default false, currently has no effect for this kind of device

GensetDevices:                                             # optional, a list of generator set control devices
  genset0:                                                 # mandatory, an arbitrary name used for logging and for referencing in other config sections
    Filter:                                                # currently ignored, all registers of a genset device are always created
    RestartInterval: 200ms                                 # optional, default 200ms, how fast to restart the device if it fails / disconnects
    RestartIntervalMaxBackoff: 1m                          # optional, default 1m, when it fails, the restart interval is exponentially increased up to this maximum
    LogDebug: false                                        # optional, default false, currently ignored
    LogComDebug: false                                     # optional, default false, currently ignored

    InputBindings:                                         # optional, a list of input bindings
      tcw241:                                              # the device name of the input device
        IOAvailable: Available                             # key: the target value of the genset controller; value: register name of input device
        ArmSwitch: DI1
        ResetSwitch: DI2
        FireDetected: DI3

      modbus-finder:                                       # the device name of a second input device providing data
        OutputAvailable: Available
        U1: U1
        U2: U2
        U3: U3
        P1: P1
        P2: P2
        P3: P3
        F: F

    OutputBindings:                                        # optional, a list of output bindings
      modbus-rtu0:                                         # the device name of the output device
        Ignition: CH1                                      # key: the source value of the genset controller; value: register name of output device
        Starter: CH2
        Fan: CH3
        Pump: CH4
        Load: CH5

    PrimingTimeout: 10s                                    # optional, default 10s, time in priming (only fuel pump and fan on) state
    CrankingTimeout: 10s                                   # optional, default 10s, maximum time in cranking state
    StabilizingTimeout: 3s                                 # optional, default 3s, time spent waiting for the output to stabilize after startup
    WarmUpTimeout: 10m                                     # optional, default 10m, maximum time in warm-up state
    WarmUpMinTime: 2m                                      # optional, default 2m, minimum time in warm-up state
    WarmUpTemp: 50                                         # optional, default 50, minimum temperature to transition from warm-up to producing state
    EngineCoolDownTimeout: 5m                              # optional, default 5m, maximum time in engine cool-down state
    EngineCoolDownMinTime: 2m                              # optional, default 2m, minimum time in engine cool-down state
    EngineCoolDownTemp: 70                                 # optional, default 70, maximum temperature to transition from engine cool-down to enclosure cool-down state
    EnclosureCoolDownTimeout: 10m                          # optional, default 10m, maximum time in enclosure cool-down state
    EnclosureCoolDownMinTime: 2m                           # optional, default 2m, minimum time in enclosure cool-down state
    EnclosureCoolDownTemp: 30                              # optional, default 30, maximum temperature to transition from enclosure cool-down to ready state

    EngineTempMin: -20                                     # optional, default -20, minimum temperature the engine must have to not trigger the error state
    EngineTempMax: 90                                      # optional, default 90, maximum temperature the engine must have to not trigger the error state
    AuxTemp0Min: -20                                       # optional, default -20, minimum temperature the aux temperature sensor 0 must have to not trigger the error state
    AuxTemp0Max: 120                                       # optional, default 120, maximum temperature the aux temperature sensor 0 must have to not trigger the error state
    AuxTemp1Min: -20                                       # optional, default -20, minimum temperature the aux temperature sensor 1 must have to not trigger the error state
    AuxTemp1Max: 120                                       # optional, default 120, maximum temperature the aux temperature sensor 1 must have to not trigger the error state

    SinglePhase: false                                     # optional, default false, whether the generator is single phase or a three-phase system
    UMin: 220                                              # optional, default 220, minimum voltage the generator must have to not trigger the error state
    UMax: 240                                              # optional, default 240, maximum voltage the generator must have to not trigger the error state
    UAvgWindow: 3                                          # optional, default 3, a sliding window over which the average voltage is calculated for error detection and for the cranking to stabilizing transition
    FMin: 45                                               # optional, default 45, minimum frequency the generator must have to not trigger the error state
    FMax: 55                                               # optional, default 55, maximum frequency the generator must have to not trigger the error state
    FAvgWindow: 3                                          # optional, default 3, a sliding window over which the average frequency is calculated for error detection and for the cranking to stabilizing transition
    PMax: 1E6                                              # optional, default 1E6, maximum power per phase the generator must have to not trigger the error state
    PTotMax: 1E6                                           # optional, default 1E6, maximum total power the generator must have to not trigger the error state

Views:                                                     # optional, a list of views (=categories in the frontend / paths in the api URLs)
  - Name: victron                                          # mandatory, a technical name used in the URLs
    Title: Victron                                         # mandatory, a nice title displayed in the frontend
    Devices:                                               # optional, a list of devices to show
      - Name: bmv0                                         # mandatory, the arbitrary names defined above
        Title: Battery Monitor                             # optional, a nice title displayed in the frontend
        Filter:                                            # optional, default include all, defines which registers are shown in the view,
                                                           # The rules are applied in order beginning with IncludeRegisters (highest priority) and ending with DefaultInclude (lowest priority).
          IncludeRegisters:                                # optional, default empty, if a register is on this list, it is returned
          SkipRegisters:                                   # optional, default empty, if a register is on this list, it is not returned
          IncludeCategories:                               # optional, default empty, all registers of the given category that are not explicitly skipped are returned
          SkipCategories:                                  # optional, default empty, all registers of the given category that are not explicitly included are not returned
          DefaultInclude: True                             # optional, default true, whether to return the registers that do not match any include/skip rule
      - Name: modbus-rtu0                                  # mandatory, the arbitrary names defined above
        Title: Relay Board                                 # mandatory, a nice title displayed in the frontend
    Autoplay: true                                         # optional, default true, when true, live updates are enabled automatically when the view is open in the frontend
    AllowedUsers:                                          # optional, if empty, the view is public (accessible anonymously), otherwise only the users listed here can access it
      - test0                                              # username which is allowed to access this view
    Hidden: false                                          # optional, default false, if true, this view is not shown in the menu unless the user is logged in

```
