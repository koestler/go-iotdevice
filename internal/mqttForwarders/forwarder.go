package mqttForwarders

import (
	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
	"github.com/koestler/go-iotdevice/v4/internal/device"
	"github.com/koestler/go-iotdevice/v4/internal/mqttClient"
	"github.com/koestler/go-iotdevice/v4/internal/pool"
	"github.com/koestler/go-iotdevice/v4/internal/restarter"
	"log"
	"time"
)

type Config interface {
	ClientId() string

	AvailabilityClient() MqttSectionConfig
	AvailabilityClientTopic() string

	AvailabilityDevice() MqttSectionConfig
	AvailabilityDeviceTopic(deviceName string) string

	Structure() MqttSectionConfig
	StructureTopic(deviceName string) string

	Telemetry() MqttSectionConfig
	TelemetryTopic(deviceName string) string

	Realtime() MqttSectionConfig
	RealtimeTopic(deviceName, registerName string) string

	HomeassistantDiscovery() MqttSectionConfig
	HomeassistantDiscoveryTopic(component, nodeId, objectId string) string

	Command() MqttSectionConfig
	CommandTopic(deviceName, registerName string) string

	LogDebug() bool
}

type MqttSectionConfig interface {
	Enabled() bool
	Interval() time.Duration
	Retain() bool
	Qos() byte
	Devices() []MqttDeviceSectionConfig
}

type MqttDeviceSectionConfig interface {
	Name() string
	Filter() dataflow.RegisterFilterConf
}

func RunMqttForwarders(
	cfg Config,
	mc mqttClient.Client,
	devicePool *pool.Pool[*restarter.Restarter[device.Device]],
	stateStorage *dataflow.ValueStorage,
	commandStorage *dataflow.ValueStorage,
) {
	if sCfg := cfg.HomeassistantDiscovery(); sCfg.Enabled() {
		for _, deviceConfig := range sCfg.Devices() {
			if dev, ok := devicePool.GetByName(deviceConfig.Name()); ok {
				runHomeassistantDiscoveryForwarder(mc.GetCtx(), cfg, dev.Service(), mc, deviceConfig.Filter())
			} else {
				log.Printf("RunMqttForwarders: dev=%s not found", deviceConfig.Name())
			}
		}
	}

	// delay first avail / struct / realtime message to give hass time to first process the discovery message and then
	// get the initial state from the realtime message
	select {
	case <-mc.GetCtx().Done():
		return
	case <-time.After(time.Second):
	}

	if sCfg := cfg.AvailabilityDevice(); sCfg.Enabled() {
		for _, deviceConfig := range sCfg.Devices() {
			if dev, ok := devicePool.GetByName(deviceConfig.Name()); ok {
				runAvailabilityForwarder(mc.GetCtx(), cfg, dev.Service(), mc)
			} else {
				log.Printf("RunMqttForwarders: dev=%s not found", deviceConfig.Name())
			}
		}
	}

	if sCfg := cfg.Structure(); sCfg.Enabled() {
		for _, deviceConfig := range sCfg.Devices() {
			if dev, ok := devicePool.GetByName(deviceConfig.Name()); ok {
				runStructureForwarder(mc.GetCtx(), cfg, dev.Service(), mc, deviceConfig.Filter())
			} else {
				log.Printf("RunMqttForwarders: dev=%s not found", deviceConfig.Name())
			}
		}
	}

	if sCfg := cfg.Telemetry(); sCfg.Enabled() {
		for _, deviceConfig := range sCfg.Devices() {
			if dev, ok := devicePool.GetByName(deviceConfig.Name()); ok {
				runTelemetryForwarder(mc.GetCtx(), cfg, dev.Service(), mc, stateStorage, deviceConfig.Filter())
			} else {
				log.Printf("RunMqttForwarders: dev=%s not found", deviceConfig.Name())
			}
		}
	}

	if sCfg := cfg.Realtime(); sCfg.Enabled() {
		for _, deviceConfig := range sCfg.Devices() {
			if dev, ok := devicePool.GetByName(deviceConfig.Name()); ok {
				runRealtimeForwarder(mc.GetCtx(), cfg, dev.Service(), mc, stateStorage, deviceConfig.Filter())
			} else {
				log.Printf("RunMqttForwarders: dev=%s not found", deviceConfig.Name())
			}
		}
	}

	if sCfg := cfg.Command(); sCfg.Enabled() {
		for _, deviceConfig := range sCfg.Devices() {
			if dev, ok := devicePool.GetByName(deviceConfig.Name()); ok {
				runCommandForwarder(mc.GetCtx(), cfg, dev.Service(), mc, commandStorage, deviceConfig.Filter())
			} else {
				log.Printf("RunMqttForwarders: dev=%s not found", deviceConfig.Name())
			}
		}
	}
}
