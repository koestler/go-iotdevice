package dataflow

import (
	"context"
	"github.com/koestler/go-list"
	"maps"
	"slices"
	"sync"
)

const registerSubscriptionCap = 1024

type RegisterSubscription struct {
	ctx           context.Context
	outputChannel chan RegisterStruct
	filter        RegisterFilterFunc
	sendMutex     *sync.Mutex // prevents sending on the channel while it is being closed
}

func (s RegisterSubscription) send(r RegisterStruct) {
	s.sendMutex.Lock()
	defer s.sendMutex.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	select {
	case s.outputChannel <- r:
	case <-s.ctx.Done():
	}
}

type RegisterDb struct {
	registers     map[string]RegisterStruct // key: register name
	subscriptions *list.List[RegisterSubscription]
	lock          sync.RWMutex
	sendLock      sync.Mutex // serializes the delivery to subscriptions; never held by readers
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
	rdb.sendLock.Lock()
	defer rdb.sendLock.Unlock()

	rdb.lock.Lock()
	changed := make([]RegisterStruct, 0, len(registerStructs))
	for _, reg := range registerStructs {
		// check if present and equal
		if oldReg, ok := rdb.registers[reg.Name()]; ok && reg.Equals(oldReg) {
			continue
		}
		rdb.registers[reg.Name()] = reg
		changed = append(changed, reg)
	}
	subscriptions := make([]RegisterSubscription, 0, rdb.subscriptions.Len())
	for e := rdb.subscriptions.Front(); e != nil; e = e.Next() {
		subscriptions = append(subscriptions, e.Value)
	}
	rdb.lock.Unlock()

	// send outside of rdb.lock so a subscriber which reads the db cannot deadlock with the writer
	for _, s := range subscriptions {
		for _, reg := range changed {
			if s.filter(reg) {
				s.send(reg)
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
		sendMutex:     &sync.Mutex{},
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

		// close output channel; wait for in-flight sends (they abort as the context is done)
		s.sendMutex.Lock()
		close(s.outputChannel)
		s.sendMutex.Unlock()
	}(rdb.getFilteredUnlocked(filter))

	return s.outputChannel
}
