package game

import (
	"fmt"
	"goMud/internal/config"
	"goMud/internal/vm"
	"os"
	"path/filepath"
	"sync"

	"github.com/sirupsen/logrus"
)

type Handler struct {
	lineChannel        chan string
	lineSendingChannel chan string
	vmHandlerObject    *vm.Object
	context            *HandlerContext
	done               chan struct{}
	closeOnce          sync.Once
}

func (h *Handler) handleLines() {
	defer h.closeOnce.Do(func() { close(h.done) })
	channel := vm.GetCommandChannel()
	h.prepareContext()
	logrus.Debug("Handler started")
	for line := range h.lineChannel {
		select {
		case channel <- vm.NewMethodCallCommand(*h.vmHandlerObject, "HandleLine", []vm.Value{vm.NewStringValue(line)}, h.context):
		case <-h.done:
			return
		}
	}
}

func (h *Handler) prepareContext() {
	playerObject := h.newPlayerObject(h.lineSendingChannel)
	h.context.setPlayer(playerObject)
	if room, err := loadStartingLocation(); err != nil {
		logrus.Errorf("Skipping starting location: %v", err)
	} else {
		h.context.setRoom(room)
	}
}

func NewHandler(lineChannel chan string, lineSendingChannel chan string) (*Handler, error) {
	return NewHandlerWithGMCP(lineChannel, lineSendingChannel, nil, nil)
}

func NewHandlerWithGMCP(lineChannel chan string, lineSendingChannel chan string, gmcpIn chan GMCPMessage, gmcpOut chan GMCPMessage) (*Handler, error) {
	cfg := config.GetConfig()
	mudlibPath := cfg.MudlibConfig.MudlibPath

	// Full Hybrid MUD World mode when world.gms exists in mudlibPath
	if _, err := os.Stat(filepath.Join(mudlibPath, "world.gms")); err == nil {
		w, err := GetWorld()
		if err != nil {
			return nil, fmt.Errorf("failed to initialize world: %w", err)
		}
		w.AttachSessionWithGMCP(lineChannel, lineSendingChannel, gmcpIn, gmcpOut)
		return &Handler{
			lineChannel:        lineChannel,
			lineSendingChannel: lineSendingChannel,
		}, nil
	}

	// Legacy / example player_handler.gms mode
	vmHandlerObject, err := vm.NewObject("player_handler")
	if err != nil {
		return nil, fmt.Errorf("failed to load player_handler: %w", err)
	}
	handler := &Handler{
		lineChannel:        lineChannel,
		lineSendingChannel: lineSendingChannel,
		vmHandlerObject:    vmHandlerObject,
		context:            newHandlerContext(),
		done:               make(chan struct{}),
	}
	go handler.handleLines()
	return handler, nil
}

func (h *Handler) newPlayerObject(lineChannel chan string) *vm.Object {
	class := vm.NewEmptyClass("<player>")
	fromClass := vm.NewObjectFromClass(*class)
	class.RegisterInternalMethod("Send", 1, 0, func(values []vm.Value) []vm.Value {
		msg := values[0].String()
		select {
		case <-h.done:
		case lineChannel <- msg:
		default:
			logrus.Warn("Dropping legacy handler outbound message: send queue full")
		}
		return []vm.Value{}
	})
	class.RegisterInternalMethod("String", 0, 1, func(values []vm.Value) []vm.Value {
		return []vm.Value{vm.NewStringValue(fromClass.String())}
	})
	class.RegisterInternalMethod("MoveTo", 1, 0, func(values []vm.Value) []vm.Value {
		roomName, ok := vm.UnwrapString(values[0])
		if !ok {
			logrus.Errorf("MoveTo expected string room name, got %T", values[0])
			return []vm.Value{}
		}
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
	startRoom := config.GetConfig().MudlibConfig.StartingRoom
	if startRoom == "" {
		startRoom = "locations/room_a"
	}
	return getOrInitializeRoom(startRoom)
}
