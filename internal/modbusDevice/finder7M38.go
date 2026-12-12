package modbusDevice

// protocol documentations:
// - https://cdn.findernet.com/app/uploads/Benutzerhandbuch_Typ_7M38_DE.pdf
// - https://cdn.findernet.com/app/uploads/Modbus-7M24-7M38_v2_30062021.pdf

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"github.com/koestler/go-iotdevice/v4/internal/dataflow"
)

const FinderFunctionReadInputRegisters FunctionCode = 0x04

const InputRegisterAddressOffset = 30000

func runFinder7M38(ctx context.Context, c *DeviceStruct) (err error, immediateError bool) {
	log.Printf("finder7M38Device[%s]: start Finder 7M.38 source", c.Name())

	// assign registers
	registers := RegisterList7M38()
	registers = dataflow.FilterRegisters(registers, c.Config().Filter())

	if len(registers) < 1 {
		return fmt.Errorf("no registers found for device %s", c.Name()), true
	}

	// ping the device
	if _, err := FinderReadRegister(c, registers[0]); err != nil {
		return err, true
	}

	// put registers into the db
	addToRegisterDb(c.RegisterDb(), registers)

	// setup polling
	if err := execPoll(ctx, c, registers, false); err != nil {
		return err, true
	}

	// send connected now, disconnected when this routine stops
	c.SetAvailable(true)
	defer func() {
		c.SetAvailable(false)
	}()

	ticker := time.NewTicker(c.modbusConfig.PollInterval())
	pollCounter := 0
	var failures pollFailures

	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, false
		case <-ticker.C:
			reducedSet := pollCounter%60 != 0
			pollCounter++

			if err := failures.handle(c.Name(), execPoll(ctx, c, registers, reducedSet)); err != nil {
				return err, false
			}
		}
	}
}

func execPoll(ctx context.Context, c *DeviceStruct, registers []FinderRegister, reducedSet bool) error {
	start := time.Now()

	// fetch registers
	for _, register := range registers {
		if reducedSet {
			// skip registers that change rarely (device info, energy counters); those are only read every 60th poll
			if c := register.Category(); c == "Device Info" || c == "Energy Counter" {
				continue
			}
		}

		v, err := FinderReadRegister(c, register)

		if err != nil {
			return err
		}

		c.StateStorage().Fill(v)

		// abort loop when context expires
		select {
		case <-ctx.Done():
			return nil
		default:
			// continue the loop
		}
	}

	if c.Config().LogDebug() {
		log.Printf(
			"finder7M38Device[%s]: registers fetched, took=%.3fs",
			c.Name(),
			time.Since(start).Seconds(),
		)
	}

	return nil
}

var RegisterList7M38FloatRegisters = []struct {
	addr                  uint16
	sort                  int
	cat, name, desc, unit string
}{
	{32480, 620, "Device Info", "RunTime", "Run time", "s"},
	{32484, 0, "Essential", "UAvgPN", "Uavg (phase to neutral)", "V"},
	{32486, 1, "Essential", "UAvgPP", "Uavg (phase to phase)", "V"},
	{32488, 100, "Current", "SI", "ΣI", "A"},
	{32490, 25, "Essential", "Pt", "Active Power Total", "W"},
	{32496, 26, "Essential", "PFt", "Power Factor Total", ""},
	{32498, 5, "Essential", "F", "Frequency", "Hz"},
	{32500, 10, "Essential", "U1", "U1", "V"},
	{32502, 11, "Essential", "U2", "U2", "V"},
	{32504, 12, "Essential", "U3", "U3", "V"},
	{32508, 300, "Phase Geometry", "U12", "U12", "V"},
	{32510, 301, "Phase Geometry", "U23", "U23", "V"},
	{32512, 302, "Phase Geometry", "U31", "U31", "V"},
	{32516, 101, "Current", "I1", "I1", "A"},
	{32518, 102, "Current", "I2", "I2", "A"},
	{32520, 103, "Current", "I3", "I3", "A"},
	{32528, 106, "Current", "Iavg", "Iavg", "A"},
	{32530, 20, "Essential", "P1", "Active Power Phase L1", "W"},
	{32532, 21, "Essential", "P2", "Active Power Phase L2", "W"},
	{32534, 22, "Essential", "P3", "Active Power Phase L3", "W"},
	{32538, 202, "Power", "Q1", "Reactive power phase L1", "var"},
	{32540, 203, "Power", "Q2", "Reactive power phase L2", "var"},
	{32542, 204, "Power", "Q3", "Reactive power phase L3", "var"},
	{32544, 205, "Power", "Qt", "Reactive Power Total", "var"},
	{32546, 206, "Power", "S1", "Apparent power phase L1", "VA"},
	{32548, 207, "Power", "S2", "Apparent power phase L2", "VA"},
	{32550, 208, "Power", "S3", "Apparent power phase L3", "VA"},
	{32552, 209, "Power", "St", "Apparent Power Total", "VA"},
	{32554, 210, "Power", "PF1", "Power factor phase 1", ""},
	{32556, 211, "Power", "PF2", "Power factor phase 2", ""},
	{32558, 212, "Power", "PF3", "Power factor phase 3", ""},
	{32562, 214, "Power", "CIPF1", "CAP/IND power factor phase 1", ""},
	{32564, 215, "Power", "CIPF2", "CAP/IND power factor phase 2", ""},
	{32566, 216, "Power", "CIPF3", "CAP/IND power factor phase 3", ""},
	{32568, 217, "Power", "CIPFt", "CAP/IND P. F. Total", ""},
	{32570, 310, "Phase Geometry", "J1", "φ1 (angle between U1 and I1)", "°"},
	{32572, 311, "Phase Geometry", "J2", "φ2 (angle between U2 and I2)", "°"},
	{32574, 312, "Phase Geometry", "J3", "φ3 (angle between U3 and I3)", "°"},
	{32576, 313, "Phase Geometry", "Jt", "Power Angle Total (atan2(Pt,Qt))", "°"},
	{32578, 314, "Phase Geometry", "J12", "φ12 (angle between U1 and U2)", "°"},
	{32580, 315, "Phase Geometry", "J23", "φ23 (angle between U2 and U3)", "°"},
	{32582, 316, "Phase Geometry", "J31", "φ31 (angle between U3 and U1)", "°"},
	{32588, 400, "Distortion", "I1Thd", "I1 THD", "%"},
	{32590, 401, "Distortion", "I2Thd", "I2 THD", "%"},
	{32592, 402, "Distortion", "I3Thd", "I3 THD", "%"},
	{32594, 403, "Distortion", "U1Thd", "U1 THD", "%"},
	{32596, 404, "Distortion", "U2Thd", "U2 THD", "%"},
	{32598, 405, "Distortion", "U3Thd", "U3 THD", "%"},
	{32638, 500, "Energy Counter", "EcN1", "Energy Counter n1", "Wh"},
	{32640, 501, "Energy Counter", "EcN2", "Energy Counter n2", "varh"},
	{32642, 502, "Energy Counter", "EcN3", "Energy Counter n3", "Wh"},
	{32644, 503, "Energy Counter", "EcN4", "Energy Counter n4", "varh"},
	{32658, 40, "Essential", "InternalTemp", "Internal Temperature", "°C"},
	{32750, 510, "Energy Counter", "ActiveTariff", "Active Tariff", ""},
	{32760, 520, "Energy Counter", "Ec1", "Energy Counter 1", ""},
	{32762, 521, "Energy Counter", "Ec2", "Energy Counter 2", ""},
	{32764, 522, "Energy Counter", "Ec3", "Energy Counter 3", ""},
	{32766, 523, "Energy Counter", "Ec4", "Energy Counter 4", ""},
	{32768, 524, "Energy Counter", "Ec5", "Energy Counter 5", ""},
	{32770, 525, "Energy Counter", "Ec6", "Energy Counter 6", ""},
	{32772, 526, "Energy Counter", "Ec7", "Energy Counter 7", ""},
	{32774, 527, "Energy Counter", "Ec8", "Energy Counter 8", ""},
	{32776, 528, "Energy Counter", "Ec9", "Energy Counter 9", ""},
	{32778, 529, "Energy Counter", "Ec10", "Energy Counter 10", ""},
	{32780, 530, "Energy Counter", "Ec11", "Energy Counter 11", ""},
	{32782, 531, "Energy Counter", "Ec12", "Energy Counter 12", ""},
	{32784, 532, "Energy Counter", "Ec13", "Energy Counter 13", ""},
	{32786, 533, "Energy Counter", "Ec14", "Energy Counter 14", ""},
	{32788, 534, "Energy Counter", "Ec15", "Energy Counter 15", ""},
	{32790, 535, "Energy Counter", "Ec16", "Energy Counter 16", ""},
	{32985, 610, "Device Info", "Unom", "Nominal phase voltage", "V"},
	{32987, 611, "Device Info", "Inom", "Nominal phase current", "A"},
	{32989, 612, "Device Info", "Pnom", "Nominal phase power", "W"},
	{32991, 613, "Device Info", "Ptot", "Nominal total power", "W"},
	{32993, 614, "Device Info", "Itot", "Nominal total current", "A"},
	{32995, 615, "Device Info", "Fnom", "Nominal frequency", "Hz"},
}

var invalidEnum = map[int]string{
	0: "valid",
	1: "invalid",
}

var RegisterList7M38 = func() []FinderRegister {
	productRegisters := []FinderRegister{
		NewFinderRegister(
			"Device Info",
			"ModelNumber",
			"Model Number",
			FinderTStr16,
			30001, 30008,
			nil, -1,
			"",
			600,
		),
		NewFinderRegister(
			"Device Info",
			"SerialNumber",
			"Serial Number",
			FinderTStr8,
			30009, 30012,
			nil, -1,
			"",
			601,
		),
		NewFinderRegister(
			"Device Info",
			"SoftwareReference",
			"Software Reference",
			FinderT1,
			30013, 30013,
			nil, -1,
			"",
			602,
		),
		NewFinderRegister(
			"Device Info",
			"HardwareReference",
			"Hardware Reference",
			FinderTStr2,
			30014, 30014,
			nil, -1,
			"",
			603,
		),
		NewFinderRegister(
			"Essential",
			"P1valid",
			"Phase 1 measurement",
			FinderT1,
			30101, 30101,
			invalidEnum,
			0,
			"",
			30,
		),
		NewFinderRegister(
			"Essential",
			"P2valid",
			"Phase 2 measurement",
			FinderT1,
			30101, 30101,
			invalidEnum,
			1,
			"",
			31,
		),
		NewFinderRegister(
			"Essential",
			"P3valid",
			"Phase 3 measurement",
			FinderT1,
			30101, 30101,
			invalidEnum,
			2,
			"",
			32,
		),
	}

	ret := make([]FinderRegister, 0, len(productRegisters)+len(RegisterList7M38FloatRegisters))
	ret = append(ret, productRegisters...)

	for _, fr := range RegisterList7M38FloatRegisters {
		ret = append(ret,
			NewFinderRegister(
				fr.cat,
				fr.name,
				fr.desc,
				FinderTFloat,
				fr.addr, fr.addr+1,
				nil, -1,
				fr.unit,
				fr.sort,
			),
		)
	}

	return ret
}

func FinderReadRegister(c *DeviceStruct, reg FinderRegister) (v dataflow.Value, err error) {
	if c.Config().LogComDebug() {
		log.Printf("finder7M38Device[%s]: FinderReadRegister, registerName=%s, addressBegin=%d, addressEnd=%d",
			c.Name(), reg.Name(), reg.addressBegin, reg.addressEnd,
		)
	}

	switch rt := reg.RegisterType(); rt {
	case dataflow.NumberRegister:
		switch frt := reg.registerType; frt {
		case FinderTFloat:
			return FinderReadFloatRegister(c, reg)
		case FinderT1:
			return FinderReadUInt16Register(c, reg)
		default:
			return nil, fmt.Errorf("FinderReadRegister does not implement finderRegisterType=%d", frt)
		}
	case dataflow.EnumRegister:
		return FinderReadEnumRegister(c, reg)
	case dataflow.TextRegister:
		return FinderReadStringRegister(c, reg)
	default:
		return nil, fmt.Errorf("FinderReadRegister does not implement registerType=%s", rt)
	}
}

func FinderReadFloatRegister(c *DeviceStruct, register FinderRegister) (v dataflow.Value, err error) {
	response, err := FinderReadInputRegisters(c, register)
	if err != nil {
		return nil, err
	}

	var floatValue float32
	buf := bytes.NewReader(response)
	if err := binary.Read(buf, binary.BigEndian, &floatValue); err != nil {
		return nil, fmt.Errorf("conversion to float32 failed: %w", err)
	}

	if c.Config().LogDebug() {
		log.Printf("finder7M38Device[%s]: FinderReadFloatRegister: registerName=%s, floatValue=%f", c.Name(), register.Name(), floatValue)
	}

	v = dataflow.NewNumericRegisterValue(
		c.Name(),
		register,
		float64(floatValue),
	)

	return
}

func FinderReadUInt16Register(c *DeviceStruct, register FinderRegister) (v dataflow.Value, err error) {
	response, err := FinderReadInputRegisters(c, register)
	if err != nil {
		return nil, err
	}

	var uint16Value uint16
	buf := bytes.NewReader(response)
	if err := binary.Read(buf, binary.BigEndian, &uint16Value); err != nil {
		return nil, fmt.Errorf("conversion to uint16 failed: %w", err)
	}

	if c.Config().LogDebug() {
		log.Printf("finder7M38Device[%s]: FinderReadUInt16Register: registerName=%s, uint16Value=%d", c.Name(), register.Name(), uint16Value)
	}

	v = dataflow.NewNumericRegisterValue(
		c.Name(),
		register,
		float64(uint16Value),
	)

	return
}

func FinderReadEnumRegister(c *DeviceStruct, register FinderRegister) (v dataflow.Value, err error) {
	response, err := FinderReadInputRegisters(c, register)
	if err != nil {
		return nil, err
	}

	var uint16Value uint16
	buf := bytes.NewReader(response)
	if err := binary.Read(buf, binary.BigEndian, &uint16Value); err != nil {
		return nil, fmt.Errorf("conversion to uint16 failed: %w", err)
	}

	if c.Config().LogDebug() {
		log.Printf("finder7M38Device[%s]: FinderReadEnumRegister: registerName=%s, uint16Value=%d", c.Name(), register.Name(), uint16Value)
	}

	enumIdx := int(uint16Value)

	if bit := register.bit; bit >= 0 {
		enumIdx = (enumIdx >> bit) & 1
	}

	if _, ok := register.Enum()[enumIdx]; !ok {
		return nil, fmt.Errorf("invalid enumIdx=%d", enumIdx)
	}

	v = dataflow.NewEnumRegisterValue(
		c.Name(),
		register,
		enumIdx,
	)

	return
}

func FinderReadStringRegister(c *DeviceStruct, register FinderRegister) (v dataflow.Value, err error) {
	response, err := FinderReadInputRegisters(c, register)
	if err != nil {
		return nil, err
	}

	if c.Config().LogDebug() {
		log.Printf("finder7M38Device[%s]: FinderReadStringRegister: registerName=%s, stringValue=%s", c.Name(), register.Name(), response)
	}

	v = dataflow.NewTextRegisterValue(
		c.Name(),
		register,
		string(response),
	)

	return
}

func FinderReadInputRegisters(c *DeviceStruct, register FinderRegister) (response []byte, err error) {
	for range 8 {
		response, err = FinderReadInputRegistersRaw(c, register)
		if err == nil {
			return
		}
	}
	return
}

func FinderReadInputRegistersRaw(c *DeviceStruct, register FinderRegister) (response []byte, err error) {
	var requestPayload bytes.Buffer

	// write starting register
	err = binary.Write(&requestPayload, byteOrder, register.addressBegin-InputRegisterAddressOffset)
	if err != nil {
		return
	}
	// write register count
	err = binary.Write(&requestPayload, byteOrder, uint16(register.CountRegisters()))
	if err != nil {
		return
	}

	// finder registers are 16 bit wide
	responsePayloadLength := register.CountBytes()

	begin := time.Now()
	response, err = callFunction(
		c.modbus.WriteRead,
		c.modbusConfig.Address(),
		FinderFunctionReadInputRegisters,
		requestPayload.Bytes(),
		1+responsePayloadLength, // 1 byte for byte count + payload
	)
	if c.Config().LogDebug() {
		log.Printf("FinderReadInputRegisters: callFunction: took=%s", time.Since(begin))
	}

	if err != nil {
		return
	}

	byteCount := response[0]

	if int(byteCount) != responsePayloadLength {
		err = fmt.Errorf("FinderReadInputRegistersRaw: expected byte count to be %d but got %d", responsePayloadLength, byteCount)
		return
	}

	// first byte should be payload length
	response = response[1:]

	return
}
