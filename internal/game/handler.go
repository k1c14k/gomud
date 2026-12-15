package game

import (
	"goMud/internal/vm"

	"github.com/sirupsen/logrus"
)

type Handler struct {
	lineChannel        chan string
	lineSendingChannel chan string
	vmHandlerObject    vm.Object
	context            HandlerContext
}

func (h *Handler) handleLines() {
	channel := vm.GetCommandChannel()
	h.prepareContext()
	logrus.Debug("Handler started")
	for line := range h.lineChannel {
		channel <- vm.NewMethodCallCommand(h.vmHandlerObject, "HandleLine", []vm.Value{vm.NewStringValue(line)}, &h.context)
	}
}

func (h *Handler) prepareContext() {
	playerObject := h.newPlayerObject(h.lineSendingChannel)
	h.context.setPlayer(playerObject)
	room, err := loadStartingLocation()
	if err != nil {
		logrus.Errorf("Skipping starting location: %v", err)
		return
	}
	h.context.setRoom(room)
}

func NewHandler(lineChannel chan string, lineSendingChannel chan string) (*Handler, error) {
	handlerObject, err := vm.NewObject("player_handler")
	if err != nil {
		return nil, err
	}
	handler := &Handler{
		lineChannel:        lineChannel,
		lineSendingChannel: lineSendingChannel,
		vmHandlerObject:    *handlerObject,
		context:            *newHandlerContext(),
	}
	go handler.handleLines()
	return handler, nil
}

func (h *Handler) newPlayerObject(lineChannel chan string) *vm.Object {
	class := vm.NewEmptyClass("<player>")
	fromClass := vm.NewObjectFromClass(*class)
	class.RegisterInternalMethod("Send", 1, 0, func(values []vm.Value) []vm.Value {
		lineChannel <- values[0].String()
		return []vm.Value{}
	})
	class.RegisterInternalMethod("String", 0, 1, func(values []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(fromClass.String())}
	})
	class.RegisterInternalMethod("MoveTo", 1, 0, func(values []vm.Value) []vm.Value {
		roomName := values[0].(*vm.StringValue).Value
		room, err := getOrInitializeRoom(roomName)
		if err != nil {
			logrus.Errorf("Skipping room %q: %v", roomName, err)
			return []vm.Value{}
		}
		h.context.setRoom(room)
		return []vm.Value{}

	})
	return fromClass
}

func loadStartingLocation() (*vm.Object, error) {
	return vm.NewObject("locations/room_a")
}
