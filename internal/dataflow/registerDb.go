package dataflow

import (
	"context"
	"github.com/koestler/go-list"
	"maps"
	"slices"
	"sync"
)

// AddStruct sends to the subscriptions while holding the lock, so the buffer must be larger than
// the number of registers added at once; otherwise a subscriber waiting for the lock can deadlock the writer.
const registerSubscriptionCap = 1024

type RegisterSubscription struct {
	ctx           context.Context
	outputChannel chan RegisterStruct
	filter        RegisterFilterFunc
}

type RegisterDb struct {
	registers     map[string]RegisterStruct // key: register name
	subscriptions *list.List[RegisterSubscription]
	lock          sync.RWMutex
}

func NewRegisterDb() (registerDb *RegisterDb) {
	return &RegisterDb{
		registers:     make(map[string]RegisterStruct),
		subscriptions: list.New[RegisterSubscription](),
	}
}

func (rdb *RegisterDb) Add(registers ...Register) {
	// convert interface type to structs
	registerStructs := make([]RegisterStruct, len(registers))
	for i, r := range registers {
		registerStructs[i] = NewRegisterStructByInterface(r)
	}
	rdb.AddStruct(registerStructs...)
}

func (rdb *RegisterDb) AddStruct(registerStructs ...RegisterStruct) {
	rdb.lock.Lock()
	defer rdb.lock.Unlock()

	for _, reg := range registerStructs {
		// check if present and equal
		oldReg, ok := rdb.registers[reg.Name()]
		if ok && reg.Equals(oldReg) {
			continue
		}

		// save to map
		rdb.registers[reg.Name()] = reg

		// forward to subscriptions
		for e := rdb.subscriptions.Front(); e != nil; e = e.Next() {
			s := e.Value
			if s.filter(reg) {
				s.outputChannel <- reg
			}
		}
	}

}

func (rdb *RegisterDb) GetAll() []RegisterStruct {
	rdb.lock.RLock()
	defer rdb.lock.RUnlock()

	return slices.Collect(maps.Values(rdb.registers))
}

func (rdb *RegisterDb) GetFiltered(filter RegisterFilterFunc) []RegisterStruct {
	rdb.lock.RLock()
	defer rdb.lock.RUnlock()

	return rdb.getFilteredUnlocked(filter)
}

func (rdb *RegisterDb) getFilteredUnlocked(filter RegisterFilterFunc) (ret []RegisterStruct) {
	ret = make([]RegisterStruct, 0)
	for _, r := range rdb.registers {
		if filter(r) {
			ret = append(ret, r)
		}
	}

	return ret
}

func (rdb *RegisterDb) GetByName(registerName string) (reg RegisterStruct, ok bool) {
	rdb.lock.RLock()
	defer rdb.lock.RUnlock()

	reg, ok = rdb.registers[registerName]
	return
}

func (rdb *RegisterDb) Subscribe(ctx context.Context, filter RegisterFilterFunc) <-chan RegisterStruct {
	s := RegisterSubscription{
		ctx:           ctx,
		outputChannel: make(chan RegisterStruct, registerSubscriptionCap),
		filter:        filter,
	}

	rdb.lock.Lock()
	defer rdb.lock.Unlock()

	// add subscription
	elem := rdb.subscriptions.PushBack(s)

	// create routine to send initial values and shut down the subscription once the context is canceled
	go func(initialRegisters []RegisterStruct) {
		// sending initial set of registers to the output chan
		for _, reg := range initialRegisters {
			s.outputChannel <- reg
		}

		<-s.ctx.Done()

		// remove from subscriptions list
		rdb.lock.Lock()
		rdb.subscriptions.Remove(elem)
		rdb.lock.Unlock()

		// close output channel
		close(s.outputChannel)
	}(rdb.getFilteredUnlocked(filter))

	return s.outputChannel
}
