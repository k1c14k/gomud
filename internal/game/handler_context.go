package game

import (
	"goMud/internal/vm"
	"sync"
)

type HandlerContext struct {
	mu     sync.RWMutex
	player *vm.ObjectValue
	room   *vm.ObjectValue
}

func newHandlerContext() *HandlerContext {
	return &HandlerContext{}
}

func (h *HandlerContext) GetObjectValueFromContext(key string) *vm.ObjectValue {
	h.mu.RLock()
	defer h.mu.RUnlock()
	switch key {
	case "player":
		return h.player
	case "room":
		return h.room
	}
	return nil
}

func (h *HandlerContext) setPlayer(object *vm.Object) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if object == nil {
		h.player = nil
		return
	}
	h.player = vm.NewObjectValue(object)
}

func (h *HandlerContext) setRoom(location *vm.Object) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if location == nil {
		h.room = nil
		return
	}
	h.room = vm.NewObjectValue(location)
}
